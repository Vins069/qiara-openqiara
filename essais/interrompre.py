#!/usr/bin/env python3
"""interrompre.py <facon> <temoin> <sortie> <commande...> : joue une commande dans un vrai terminal (pty) et l'interrompt
des que le fichier <temoin> existe (« dit:texte » : des que ce texte est affiche). Facons : ctrlc, deux-ctrlc (le second 1 s apres), fenetre (terminal ferme), term
(SIGTERM). Ce qui s'affiche va dans <sortie> ; le code rendu est celui de la commande (128 + signal si elle en meurt,
99 si elle ne s'arrete pas en 60 s, 98 si le temoin n'est jamais venu)."""
import os, pty, select, signal, sys, time

facon, temoin, sortie, cmd = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4:]
pid, fd = pty.fork()
if pid == 0:
    # signaux comme dans un terminal neuf : un banc lance en arriere-plan les transmet ignores, et bash ne peut alors plus les attraper
    for x in (signal.SIGHUP, signal.SIGINT, signal.SIGQUIT, signal.SIGPIPE, signal.SIGTERM):
        signal.signal(x, signal.SIG_DFL)
    os.execvp(cmd[0], cmd)
f = open(sortie, "wb")


def vu():
    if temoin.startswith("dit:"):
        return temoin[4:].encode() in open(sortie, "rb").read()
    return os.path.exists(temoin)


def lire(duree):
    """recopie ce qui s'affiche pendant <duree> secondes ; faux quand le terminal est fini"""
    fin = time.time() + duree
    while time.time() < fin:
        if select.select([fd], [], [], 0.1)[0]:
            try:
                d = os.read(fd, 4096)
            except OSError:
                return False
            if not d:
                return False
            f.write(d)
            f.flush()
    return True


t = time.time()
while not vu() and time.time() - t < 60 and lire(0.2):
    pass
if not vu():
    os.kill(pid, signal.SIGKILL)
    sys.exit(98)
lire(0.5)
if facon == "fenetre":
    os.close(fd)
elif facon == "term":
    os.kill(pid, signal.SIGTERM)
else:
    os.write(fd, b"\x03")
    if facon == "deux-ctrlc":
        lire(1)
        try:
            os.write(fd, b"\x03")
        except OSError:
            pass
t = time.time()
while time.time() - t < 60:
    if facon == "fenetre" or not lire(0.2):
        time.sleep(0.2)
    p, s = os.waitpid(pid, os.WNOHANG)
    if p:
        c = os.waitstatus_to_exitcode(s)
        sys.exit(c if c >= 0 else 128 - c)
os.kill(pid, signal.SIGKILL)
sys.exit(99)
