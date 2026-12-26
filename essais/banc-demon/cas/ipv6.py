"""D-014 : le réglage network.disable_ipv6 coupe l'IPv6 du Wi-Fi ; sans lui, et avec HomeKit, rien ne change."""
from banc import *

F = "/proc/sys/net/ipv6/conf/ssv0/disable_ipv6"


def lu():
    return open(F).read().strip()


def adresse():
    return any(l.split()[-1] == "ssv0" for l in open("/proc/net/if_inet6"))


m = None
for nom, config, coupe in (("sans réglage", {}, False),
                           ("réglage allumé, HomeKit activé", {"network": {"disable_ipv6": True}, "homekit": {"enabled": True}}, False),
                           ("réglage allumé", {"network": {"disable_ipv6": True}}, True)):
    with open(F, "w") as f:                       # ce que fait boot.sh
        f.write("0")
    attend(adresse, 5)
    d = Demon(config=config, mcu=m)
    d.pret()
    m = d.mcu
    attend(lambda: lu() == "1", 3)
    bon(f"{nom} : IPv6 {'coupé' if coupe else 'laissé'}", lu() == ("1" if coupe else "0") and adresse() != coupe, lu())
    bon(f"{nom} : la page répond en IPv4", d.api("GET", "/api/v1/status")[0] == 200)
    d.arrete()
fin()
