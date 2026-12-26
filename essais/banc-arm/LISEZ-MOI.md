# Banc ARM

Il joue QIARA Plus (surveillant, lanceur, mises à jour) et le **programme livré** avec le shell, les commandes et le type de processeur de la caméra, sans caméra. Il remplace le banc de la V17, perdu : les suites `test-setup`, `test-essai` et `test-distribution`, injouables en V19, se jouent de nouveau.

## Lancer

Linux 6.7 ou plus, `qemu-user-static` (Debian ou Ubuntu), `dpkg-deb`, `unzip`, Go. Root n'est pas nécessaire.

```
bash essais/banc-arm/banc-arm.sh                  # tout : 13 suites et 4 cas, 20 à 30 minutes sur 2 cœurs
bash essais/banc-arm/banc-arm.sh --suites         # les 13 suites de qiara-plus/test : 356 contrôles attendus
bash essais/banc-arm/banc-arm.sh programme-livre  # un seul cas, moins d'une minute
bash essais/banc-arm/banc-arm.sh passage-versions # V19 -> V20 signée -> V19, 2 à 3 minutes
bash essais/banc-arm/paquets-go-arm.sh            # essais Go des 12 paquets critiques, compilés en ARMv7
sudo bash essais/banc-arm/suites-pc.sh             # 10 des 13 suites, avec le shell de ce PC : 287 contrôles (271 ou 272 annoncés)
```

- `PROGRAMME=<fichier>` : essayer un programme ARM qui vient d'être construit, au lieu de celui du zip.
- `BANC_ARM_CACHE=<dossier>` : où garder les paquets ARM. Au premier lancement, quatre paquets d'Ubuntu 24.04 (4,4 Mo) sont téléchargés de ports.ubuntu.com, puis contrôlés par leur empreinte SHA-256. Pour travailler sans réseau, garder ce dossier.
- Ni le dépôt ni ce dossier ne doivent être sous `/tmp` : le banc y met son propre `/tmp`.
- Ne pas modifier les scripts pendant que le banc tourne.

## Ce qui est joué

| Quoi | Contenu |
|---|---|
| `qiara-plus/test/test-*.sh` | les 13 suites, sans aucune modification : audit 22, distribution 11, essai 11, guard 30, launch 36, setup 47, ssh 33, update 31, v5 19, v6 53, v7 23, v8 21, videogone 19 |
| `cas/programme-livre.sh` | le vrai `openqiarad` ARM démarre, donne sa version, sert la page, s'arme et commande la sirène |
| `cas/passage-versions.sh` | la V19 publiée, sous QIARA Plus, installe seule la V20 signée ; coupure, alarme armée ; retour à la V19, qui relit alarme et réglages ; images H.265 identiques dans les deux versions |
| `cas/qp-etats-abimes.sh` | coupure de courant au mauvais moment, verrou dont le numéro est repris (S-12, S-13) |
| `cas/qp-maj-outils-ratee.sh` | mise à jour des outils de QIARA Plus qui échoue (S-02) |

`CONNU <constat>` : défaut constaté, pas encore corrigé (les trois ci-dessus sont prévus en V21). Le banc échoue exprès le jour où il est corrigé, pour que le contrôle devienne ordinaire. `OQ_DEFAUTS=stricts` les compte comme des échecs.

**356 contrôles, et non 341.** Le nombre 341, cité depuis la V17, est la somme des totaux annoncés par les suites. Deux d'entre elles réutilisent par erreur la variable de leur compteur : `test-v5` joue 19 contrôles et en annonce 12, `test-videogone` en joue 19 et en annonce 10 ou 11 selon la vitesse de la machine. Aucun contrôle ne manque ; seul le total est faux. Le banc compte donc les lignes, et rappelle la somme annoncée (340 ou 341). `qiara-plus/` étant gelé en V20, les deux suites seront corrigées en V21.

## Ce que le banc simule

- **Shell et commandes** : `bash` 5.2.21 et BusyBox 1.36.1 en ARMv7, exécutés par qemu dans un espace privé (fichiers, processus, réseau). Rien n'est installé ni déclaré sur la machine.
- **OpenQiara, pour QIARA Plus** : `fausse-application/`, 60 lignes, qui ouvre le port et écrit sa santé ; cinq variantes, dont une qui sort aussitôt et une qui n'écrit jamais sa santé.
- **Commandes du constructeur** : fausses, notées ou sans effet.

`passage-versions` construit ses deux programmes lui-même (`preparer-passage.sh` : zig 0.17.0, `openssl`, et l'historique git jusqu'à la V19). Ce sont les vraies sources, à quatre détails près, dits en tête du fichier : clé et autorité HTTPS jetables, première vérification à 20 s, écoute de la vidéo sans choix d'interface. Aucune vraie clé n'est utilisée, et leurs numéros (1 et 2) ne sont pas ceux des versions publiées.

## Ce qu'il ne prouve pas

- qemu exécute les programmes, pas le noyau : c'est celui du PC, pas le 4.9 de la caméra. Vitesse, mémoire et délais ne valent rien pour la caméra.
- Versions proches de celles de la caméra, pas les siennes : BusyBox d'Ubuntu n'a pas les mêmes options.
- Deux commandes sont remplacées parce que qemu ou l'espace privé ne les permettent pas : `nohup` et `dmesg`.
- Ni `boot.sh`, ni `rcS.real`, ni vraie carte SD, ni vraie coupure de courant.
- `passage-versions` : le faux GitHub, le faux flux vidéo et les délais raccourcis de QIARA Plus ne sont pas ceux d'une caméra.
- qemu 8.2 refuse un réglage de l'écoute vidéo (`IP_MULTICAST_IF`) : le programme livré, non modifié, ne reçoit donc aucune image ici.
- Dans `programme-livre`, pas de `hlcamd`, pas de vidéo, pas de courtier MQTT : voir `essais/banc-demon`.

## Pièges, pour qui modifie le banc

- BusyBox appelle ses propres commandes sans lire le `PATH` : avec `ash`, les fausses commandes des suites ne serviraient pas. `/bin/sh` est donc le vrai `bash`, comme sur la caméra.
- `test-v7.sh` arrête tout `hlcamd` de la machine : toujours dans un espace de processus privé.
- `essai-memoire-vive.sh` lit la variable `QPT` : ne jamais exporter une variable de ce nom.
