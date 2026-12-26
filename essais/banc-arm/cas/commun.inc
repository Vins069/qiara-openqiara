# commun.inc : pour les cas de ce dossier. Reprend lib.sh de qiara-plus/test, sans le modifier.
. "$BANC_QPT/lib.sh"
# defaut <constat> <nom> <condition> : bon comportement attendu, absent de la version en service. S'il est la, le controle
# echoue expres : le lot qui corrige remplace alors « defaut » par un controle ordinaire (bon).
defaut() { if eval "$3"; then ko "$2 : $1 semble corrige, remplacer « defaut » par « bon » dans ce cas"; else n=$((n+1)); echo "  CONNU $1 : $2"; fi; }
bon() { if eval "$2"; then ok "$1"; else ko "$1"; fi; }
