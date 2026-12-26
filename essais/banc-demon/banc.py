"""banc.py : outils des cas du banc du démon entier (voir LISEZ-MOI.md). Bibliothèque standard seulement.

Un cas ordinaire :
    from banc import *
    c = Courtier()                      # petit courtier MQTT, dans ce processus
    d = Demon(mode="standalone", courtier=c)
    d.pret(); d.armer()
    t = d.mcu.envoie("pir 0")           # mouvement devant le détecteur 2
    bon("la sirène sonne en moins d'une seconde", d.mcu.attend(ALERTE, t, 20) < 1)
    fin()
"""
import base64, http.client, json, os, re, signal, socket, struct, subprocess, sys, threading, time

MAISON, DEHORS = "192.168.1.20", "203.0.113.9"
WEB = 8080
ALERTE = r"vers=3 charge=550505$"          # sirène : sonne
ENTREE = r"vers=3 charge=550504$"          # sirène : délai d'entrée
ARRET = r"vers=3 charge=550500$"           # sirène : désarmée, silence
ARMEE = r"vers=3 charge=5504"              # sirène : armement
JAMAIS = float("inf")

# --- contrôles -------------------------------------------------------------------------------------------------
_echecs = 0


def bon(nom, condition, detail=""):
    """Contrôle ordinaire."""
    global _echecs
    if not condition:
        _echecs += 1
    print(("ok    " if condition else "ECHEC ") + nom + (f" ({detail})" if detail != "" else ""), flush=True)


def defaut(constat, nom, condition, detail=""):
    """Bon comportement attendu, absent de la V19 (constat du plan). Présent : le défaut est corrigé, l'essai échoue
    exprès pour que le lot qui corrige remplace defaut() par bon()."""
    if condition:
        bon(f"{nom} : {constat} semble corrigé, remplacer defaut() par bon() dans ce cas", False, detail)
    else:
        print(f"CONNU {constat} : {nom}" + (f" ({detail})" if detail != "" else ""), flush=True)


def s(t):
    return "jamais" if t == JAMAIS else f"{t:.2f} s"


def attend(f, delai, pas=0.02):
    fin_ = time.time() + delai
    while time.time() < fin_:
        if f():
            return True
        time.sleep(pas)
    return bool(f())


def fin():
    for d in list(Demon.vivants):
        d.arrete()
    print("FIN", flush=True)
    sys.stdout.flush()
    os._exit(0)


# --- le courtier -----------------------------------------------------------------------------------------------
class Courtier:
    """Courtier MQTT 3.1.1 : sessions gardées, valeurs retenues, QoS 0 et 1. Sans mot de passe, TLS ni « will ».
    arrete()/demarre() : Home Assistant éteint puis rallumé ; muet = True : liaison ouverte qui ne répond plus."""

    def __init__(self, port=1883, hote="127.0.0.1"):
        self.port, self.hote, self.v = port, hote, threading.RLock()
        self.sessions, self.retenus, self.recus = {}, {}, []   # recus : (instant, sujet, valeur, retenu, dup)
        self.muet, self.l, self.conns, self.id = False, None, set(), 0
        self.demarre()

    adresse = property(lambda self: f"tcp://{self.hote}:{self.port}")

    def demarre(self):
        l = socket.socket()
        l.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        l.bind((self.hote, self.port))
        l.listen(16)
        self.l = l
        threading.Thread(target=self._accepte, args=(l,), daemon=True).start()

    def arrete(self):
        with self.v:
            l, self.l = self.l, None
            if l:
                l.shutdown(socket.SHUT_RDWR)
                l.close()
            for c in list(self.conns):
                self._coupe(c)

    def _coupe(self, c):
        try:
            c.shutdown(socket.SHUT_RDWR)
        except OSError:
            pass

    def _accepte(self, l):
        while True:
            try:
                c, _ = l.accept()
            except OSError:
                return
            c.setsockopt(socket.IPPROTO_TCP, socket.TCP_NODELAY, 1)
            with self.v:
                self.conns.add(c)
            threading.Thread(target=self._sert, args=(c,), daemon=True).start()

    @staticmethod
    def _lit(c, n):
        b = b""
        while len(b) < n:
            x = c.recv(n - len(b))
            if not x:
                raise EOFError
            b += x
        return b

    def _sert(self, c):
        try:
            while True:
                t = self._lit(c, 1)[0]
                n = dec = 0
                while True:
                    x = self._lit(c, 1)[0]
                    n |= (x & 127) << dec
                    dec += 7
                    if x < 128:
                        break
                b = self._lit(c, n)
                with self.v:
                    if not self.muet:
                        self._traite(c, t, b)
        except (OSError, EOFError):
            pass
        with self.v:
            self.conns.discard(c)
            for se in self.sessions.values():
                if se["conn"] is c:
                    se["conn"] = None
        c.close()

    @staticmethod
    def _paquet(t, corps):
        n, e = len(corps), b""
        while True:
            x, n = n & 127, n >> 7
            e += bytes([x | (128 if n else 0)])
            if not n:
                return bytes([t]) + e + corps

    def _envoie(self, c, sujet, valeur, retenu, qos):
        o = sujet.encode()
        corps = struct.pack(">H", len(o)) + o
        if qos:
            self.id = self.id % 65535 + 1
            corps += struct.pack(">H", self.id)
        try:
            c.sendall(self._paquet(0x30 | qos << 1 | int(retenu), corps + valeur.encode()))
        except OSError:
            pass

    def _traite(self, c, t, b):
        def chaine(i):
            n = struct.unpack_from(">H", b, i)[0]
            return b[i + 2:i + 2 + n], i + 2 + n
        genre = t >> 4
        if genre == 1:
            _, i = chaine(0)
            propre = bool(b[i + 1] & 2)
            ident, _ = chaine(i + 4)
            present = ident in self.sessions and not propre
            if not present:
                self.sessions[ident] = {"abo": {}, "attente": [], "conn": None}
            se = self.sessions[ident]
            se["conn"] = c
            c.sendall(bytes([0x20, 2, int(present), 0]))
            attente, se["attente"] = se["attente"], []
            for sujet, valeur in attente:
                self._envoie(c, sujet, valeur, False, 1)
        elif genre == 3:
            sujet, i = chaine(0)
            qos = t >> 1 & 3
            if qos:
                num, i = b[i:i + 2], i + 2
            sujet, valeur = sujet.decode(), b[i:].decode("utf-8", "replace")
            self.recus.append((time.time(), sujet, valeur, bool(t & 1), bool(t & 8)))
            self._diffuse(sujet, valeur, min(qos, 1), bool(t & 1))
            if qos:
                c.sendall(b"\x40\x02" + num)
        elif genre in (8, 10):
            num, i, codes, filtres = b[:2], 2, b"", []
            while i < len(b):
                f, i = chaine(i)
                filtres.append(f.decode())
                if genre == 8:
                    codes += bytes([min(b[i], 1)])
                    i += 1
            for se in self.sessions.values():
                if se["conn"] is c:
                    for k, f in enumerate(filtres):
                        if genre == 8:
                            se["abo"][f] = codes[k]
                        else:
                            se["abo"].pop(f, None)
            c.sendall(self._paquet(0x90 if genre == 8 else 0xB0, num + codes))
            if genre == 8:
                for f in filtres:
                    for sujet, valeur in list(self.retenus.items()):
                        if self._va(f, sujet):
                            self._envoie(c, sujet, valeur, True, 0)
        elif genre == 12:
            c.sendall(b"\xd0\x00")
        elif genre == 14:
            self._coupe(c)

    @staticmethod
    def _va(f, sujet):
        return re.fullmatch(re.escape(f).replace(r"\+", "[^/]*").replace(r"\#", ".*").replace("/.*", "(/.*)?"), sujet) is not None

    def _diffuse(self, sujet, valeur, qos, retenir):
        if retenir:
            self.retenus[sujet] = valeur
            if not valeur:
                del self.retenus[sujet]
        for se in self.sessions.values():
            for f, q in se["abo"].items():
                if self._va(f, sujet):
                    if se["conn"]:
                        self._envoie(se["conn"], sujet, valeur, False, min(q, qos))
                    elif min(q, qos):
                        se["attente"].append((sujet, valeur))
                    break

    def pousse(self, sujet, valeur, qos=0, retenir=False):
        """Publie comme Home Assistant ; rend l'instant."""
        with self.v:
            t = time.time()
            self._diffuse(sujet, valeur, qos, retenir)
            return t

    def sur(self, sujet, depuis=0):
        with self.v:
            return [m[2] for m in self.recus if m[1] == sujet and m[0] >= depuis]

    def abonne(self, f):
        with self.v:
            return any(se["conn"] and f in se["abo"] for se in self.sessions.values())


# --- le faux microcontrôleur -----------------------------------------------------------------------------------
class Mcu:
    """cmd/bancmcu : capteurs porte 1, mouvement 2, sirène 3, clavier 4. Chaque ligne reçue est datée.
    La sirène ne fait que répondre à « quel est ton état ? » (55 06) : 0 coupée, 2 délai de sortie, 3 armée,
    4 délai d'entrée, 5 alerte. Elle ne compte pas ses délais et n'écoute pas les détecteurs."""

    def __init__(self):
        self.lignes, self.sirene, self.v = [], 0, threading.Lock()
        self.p = subprocess.Popen(["/banc/bancmcu"], stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, bufsize=1)
        threading.Thread(target=self._lit, daemon=True).start()
        time.sleep(0.3)

    def _lit(self):
        for l in self.p.stdout:
            self.lignes.append((time.time(), l.rstrip("\n")))
            print(f"   m | {time.time() % 1000:.3f} " + l.rstrip("\n"), flush=True)
            m = re.search(r"vers=3 charge=55(00|04|05|06)(\w*)", l)
            if m and m[1] == "06":
                self.envoie(f"sirene {self.sirene}")
            elif m and m[1] == "04" and self.sirene == 0:
                self.sirene = int(m[2][10:12], 16)           # 2 : après le délai de sortie, 3 : tout de suite
            elif m and m[1] == "05" and (m[2] == "00" or self.sirene and m[2] in ("04", "05")):
                self.sirene = int(m[2], 16)

    def envoie(self, ordre):
        with self.v:
            t = time.time()
            self.p.stdin.write(ordre + "\n")
            self.p.stdin.flush()
            return t

    def attend(self, motif, depuis, delai):
        """Secondes entre depuis et la première trame qui répond au motif ; JAMAIS si rien après delai secondes."""
        trouve = []

        def f():
            for t, l in list(self.lignes):
                if t >= depuis and re.search(motif, l):
                    trouve.append(t - depuis)
                    return True
        return trouve[0] if attend(f, delai, 0.005) else JAMAIS

    def nombre(self, motif, depuis=0):
        return sum(1 for t, l in list(self.lignes) if t >= depuis and re.search(motif, l))


# --- le démon --------------------------------------------------------------------------------------------------
CAPTEURS = [
    {"id": 1, "type": "DWS", "model": "", "label": "Porte", "radio": {"addr": 1, "uid": "a1", "system_index": 3}},
    {"id": 2, "type": "PIR", "model": "", "label": "Salon", "instant": True, "radio": {"addr": 2, "uid": "a2", "system_index": 0}},
    {"id": 3, "type": "SRN", "model": "", "radio": {"addr": 3, "uid": "a3", "system_index": 1}},
    {"id": 4, "type": "KPD", "model": "", "kpd_codes": [{"password": "0000"}], "radio": {"addr": 4, "uid": "a4", "system_index": 2}},
]


class Demon:
    vivants = []

    def __init__(self, mode="standalone", courtier=None, broker=None, config=None, garder=False, mcu=None, binaire="/banc/openqiarad"):
        """broker : adresse à écrire si aucun Courtier n'est donné. config : morceaux ajoutés à openqiara.json.
        garder=True : /data est laissé tel quel (relance)."""
        self.mcu = mcu or Mcu()
        if not garder:
            conf = {"mqtt": {"broker": broker or (courtier.adresse if courtier else "")}, "web": {"enabled": True},
                    "alarm": {"mode": mode}, "video": {"codec": "h265", "bitrate": 2500000, "gop_denum": 1}, "sensors": CAPTEURS}
            for k, v in (config or {}).items():
                conf[k] = {**conf.get(k, {}), **v} if isinstance(v, dict) else v
            with open("/data/openqiara.json", "w") as f:
                json.dump(conf, f)
        self.courtier, self.journal_ = courtier, []
        self.t0 = time.time()
        self.p = subprocess.Popen([binaire, "-web", f":{WEB}"], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, errors="replace")
        threading.Thread(target=self._lit, daemon=True).start()
        Demon.vivants.append(self)

    def _lit(self):
        for l in self.p.stdout:
            self.journal_.append((time.time(), l.rstrip("\n")))
            print("   j | " + l.rstrip("\n")[:300], flush=True)

    def journal(self, motif, depuis=0):
        return [l for t, l in list(self.journal_) if t >= depuis and re.search(motif, l)]

    def pret(self, delai=90):
        """Attend que l'alarme soit prête (et la liaison MQTT, si le courtier tourne) ; rend les secondes écoulées."""
        if not attend(lambda: self.journal(r"alarm engine (started|skipped)"), delai):
            raise SystemExit("le démon n'est pas prêt : " + "\n".join(l for _, l in self.journal_[-15:]))
        t = [t for t, l in self.journal_ if re.search(r"alarm engine (started|skipped)", l)][0] - self.t0
        if self.courtier and self.courtier.l:
            if not attend(lambda: self.courtier.abonne("openqiara/alarm/set"), 30):
                raise SystemExit("le démon ne s'est pas abonné aux ordres")
        attend(lambda: self.api("GET", "/api/v1/status")[0], 10)
        return t

    def api(self, methode, chemin, corps=None, depuis=None, motdepasse=None, delai=30):
        """Appel de la page ; depuis=DEHORS : adresse source de l'extérieur. Rend (code, objet JSON ou texte)."""
        h = {"Content-Type": "application/json"}
        if motdepasse is not None:
            h["Authorization"] = "Basic " + base64.b64encode(f"admin:{motdepasse}".encode()).decode()
        c = http.client.HTTPConnection(MAISON, WEB, timeout=delai, source_address=(depuis or MAISON, 0))
        try:
            c.request(methode, chemin, json.dumps(corps) if corps is not None else None, h)
            r = c.getresponse()
            t = r.read().decode("utf-8", "replace")
        except OSError as e:
            return 0, str(e)
        finally:
            c.close()
        try:
            return r.status, json.loads(t)
        except ValueError:
            return r.status, t

    def alarme(self):
        r = self.api("GET", "/api/v1/alarm")[1]
        return r.get("state") if isinstance(r, dict) else r

    def armer(self, action="arm_away"):
        r = self.api("POST", "/api/v1/commands/alarm", {"action": action})
        time.sleep(0.3)
        return r

    def coupe_courtier(self):
        t = time.time()
        self.courtier.arrete()
        attend(lambda: self.journal("mqtt connection lost", t), 5)

    def rend_courtier(self):
        """Rallume le courtier et attend que le démon s'y soit reconnecté (paho espace ses essais)."""
        t = time.time()
        self.courtier.demarre()
        if not attend(lambda: self.journal("mqtt connected", t), 60):
            raise SystemExit("le démon n'est pas revenu sur le courtier")
        time.sleep(2)
        return t

    def config(self):
        with open("/data/openqiara.json") as f:
            return json.load(f)

    def arrete(self, sig=signal.SIGTERM):
        if self.p.poll() is None:
            self.p.send_signal(sig)
            try:
                self.p.wait(15)
            except subprocess.TimeoutExpired:
                self.p.kill()
        if self in Demon.vivants:
            Demon.vivants.remove(self)


# --- vidéo -----------------------------------------------------------------------------------------------------
class Hlcamd:
    """Le flux H.265 d'essai (160x90, 90 images, 30 images/s, image clé par seconde) joué comme hlcamd le diffuse."""

    def __init__(self):
        self.p = subprocess.Popen(["/banc/feedhlcamd", "-codec", "h265", "-file", "/banc/h265.bin"], stderr=subprocess.DEVNULL)

    def fige(self): self.p.send_signal(signal.SIGSTOP)
    def reprend(self): self.p.send_signal(signal.SIGCONT)
    def arrete(self): self.p.kill(); self.p.wait()


def unites(flux):
    """Unités NAL d'un flux Annex B."""
    return [u.rstrip(b"\0") for u in re.split(b"\0\0\0?\1", flux) if u.rstrip(b"\0")]


def genre(u): return u[0] >> 1 & 63
def image(u): return genre(u) < 32


def rtsp(depuis=MAISON, secondes=0, port=8554, chemin="openqiara"):
    """Client RTSP (TCP). Rend (servi, unités NAL reçues) ; servi = la description du flux a été donnée."""
    try:
        c = socket.create_connection((MAISON, port), timeout=10, source_address=(depuis, 0))
    except OSError:
        return False, []
    f, url, n = c.makefile("rb"), f"rtsp://{MAISON}:{port}/{chemin}", [0]

    def demande(methode, u, entetes=""):
        n[0] += 1
        c.sendall(f"{methode} {u} RTSP/1.0\r\nCSeq: {n[0]}\r\n{entetes}\r\n".encode())
        l = f.readline().decode()
        if not l:
            raise EOFError
        h = {}
        while True:
            x = f.readline().decode().strip()
            if not x:
                break
            k, _, v = x.partition(":")
            h[k.lower()] = v.strip()
        return int(l.split()[1]), h, f.read(int(h.get("content-length", 0))).decode()
    try:
        code, h, sdp = demande("DESCRIBE", url, "Accept: application/sdp\r\n")
        if code != 200 or "H265" not in sdp:
            return False, []
        if not secondes:
            return True, []
        bloc = sdp[sdp.index("m=video"):]
        piste = re.search(r"a=control:(\S+)", bloc).group(1)
        base_ = h.get("content-base", url + "/")
        piste = piste if piste.startswith("rtsp:") else base_.rstrip("/") + "/" + piste
        code, h, _ = demande("SETUP", piste, "Transport: RTP/AVP/TCP;unicast;interleaved=0-1\r\n")
        demande("PLAY", base_, f"Session: {h['session'].split(';')[0]}\r\n")
        recu, morceau, fin_ = [], b"", time.time() + secondes
        while time.time() < fin_:
            if f.read(1) != b"$":
                continue
            canal, taille = struct.unpack(">BH", f.read(3))
            p = f.read(taille)
            if canal != 0:
                continue
            p = p[12 + 4 * (p[0] & 15):]
            if genre(p) == 48:                       # plusieurs unités dans un paquet
                i = 2
                while i < len(p):
                    k = struct.unpack_from(">H", p, i)[0]
                    recu.append(p[i + 2:i + 2 + k])
                    i += 2 + k
            elif genre(p) == 49:                     # unité découpée
                if p[2] & 128:
                    morceau = bytes([p[0] & 0x81 | (p[2] & 63) << 1, p[1]])
                morceau += p[3:]
                if p[2] & 64:
                    recu.append(morceau)
            else:
                recu.append(p)
        return True, recu
    except (OSError, EOFError):
        return False, []
    finally:
        c.close()


def boites(b):
    """Boîtes MP4 de premier niveau dans b : (nom, début de la boîte, contenu)."""
    i = 0
    while i + 8 <= len(b):
        n, nom = struct.unpack_from(">I4s", b, i)
        if n < 8:
            raise ValueError(f"boîte MP4 illisible : {nom} {n}")
        yield nom.decode("latin-1"), i, b[i + 8:i + n]
        i += n


def boite(b, *chemin):
    """Contenu de la première boîte au bout du chemin."""
    for nom in chemin:
        b = next(c for n, _, c in boites(b) if n == nom)
    return b


def hls_segment(b, piste):
    """Unités NAL de la piste, dans l'ordre d'un segment MP4 fragmenté (longueur sur 4 octets, puis l'unité)."""
    recu = []
    for nom, debut, moof in boites(b):
        if nom != "moof":
            continue
        for n, _, traf in boites(moof):
            if n != "traf" or struct.unpack_from(">I", boite(traf, "tfhd"), 4)[0] != piste:
                continue
            for t, _, trun in boites(traf):
                if t != "trun":
                    continue
                drap, nb, pos = struct.unpack_from(">IIi", trun, 0)          # position des données, depuis moof
                drap &= 0xFFFFFF
                if not drap & 1 or not drap & 0x200:
                    raise ValueError(f"trun sans position ou sans tailles : {drap:x}")
                i, saut = 12 + (4 if drap & 4 else 0), 4 * bin(drap & 0xF00).count("1")
                for _ in range(nb):
                    fin_ = pos + struct.unpack_from(">I", trun, i + (4 if drap & 0x100 else 0))[0]
                    while pos < fin_:
                        k = struct.unpack_from(">I", b, debut + pos)[0]
                        recu.append(b[debut + pos + 4:debut + pos + 4 + k])
                        pos += 4 + k
                    i += saut
    return recu


def hls(secondes, motdepasse=None):
    """Lit la vidéo de la page comme un lecteur HLS, pendant secondes. Rend (paramètres VPS/SPS/PPS annoncés, unités
    NAL reçues, numéros des segments lus)."""
    h = {"Authorization": "Basic " + base64.b64encode(f"admin:{motdepasse}".encode()).decode()} if motdepasse else {}

    def lit(chemin):
        c = http.client.HTTPConnection(MAISON, WEB, timeout=30, source_address=(MAISON, 0))
        try:
            c.request("GET", "/stream/" + chemin, headers=h)
            r = c.getresponse()
            b = r.read()
            if r.status != 200:
                raise OSError(f"{chemin} : {r.status}")
            return b
        finally:
            c.close()
    maitre = lit("HLS_TEST.m3u8").decode()
    liste = [l for l in maitre.splitlines() if l and l[0] != "#"][0]
    parametres, recu, vus, piste, fin_ = [], [], [], None, time.time() + secondes
    while time.time() < fin_:
        t = lit(liste).decode()
        if piste is None:
            moov = boite(lit(re.search(r'#EXT-X-MAP:URI="([^"]+)"', t)[1]), "moov")
            trak = next(c for n, _, c in boites(moov) if n == "trak" and boite(c, "mdia", "hdlr")[8:12] == b"vide")
            tkhd = boite(trak, "tkhd")
            piste = struct.unpack_from(">I", tkhd, 20 if tkhd[0] else 12)[0]
            stsd = boite(trak, "mdia", "minf", "stbl", "stsd")
            hvcc = boite(stsd[8 + 8 + 78:], "hvcC")                          # après l'en-tête de l'entrée vidéo
            i = 23
            for _ in range(hvcc[22]):
                nb, i = struct.unpack_from(">H", hvcc, i + 1)[0], i + 3
                for _ in range(nb):
                    k = struct.unpack_from(">H", hvcc, i)[0]
                    parametres.append(hvcc[i + 2:i + 2 + k])
                    i += 2 + k
        numero = int(re.search(r"#EXT-X-MEDIA-SEQUENCE:(\d+)", t)[1])
        for l in t.splitlines():
            if l and l[0] != "#":
                if numero not in vus and "gap" not in l:
                    recu += hls_segment(lit(l), piste)
                    vus.append(numero)
                numero += 1
        time.sleep(0.3)
    return parametres, recu, vus
