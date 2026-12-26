package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/caligone/openqiara/internal/config"
)

// wifiIPv6 : l'interrupteur de l'IPv6 du Wi-Fi. Le noyau l'oublie au
// redémarrage, et boot.sh y écrit 0 avant de lancer openqiarad.
const wifiIPv6 = "/proc/sys/net/ipv6/conf/ssv0/disable_ipv6"

// applyIPv6 coupe l'IPv6 du Wi-Fi si le réglage network.disable_ipv6 le
// demande (D-014). Coupé par défaut, il ne fait rien : ni lecture, ni écriture.
func applyIPv6(ctx context.Context, cfg config.Config, path string, every time.Duration, logger *slog.Logger) {
	if !cfg.Network.DisableIPv6 {
		return
	}
	if cfg.HomeKit.Enabled {
		logger.Warn("network.disable_ipv6 ignored: HomeKit is enabled and needs IPv6")
		return
	}
	var err error
	for range 24 { // le Wi-Fi peut se faire attendre
		// Sans O_CREATE : le fichier est au noyau.
		var f *os.File
		if f, err = os.OpenFile(path, os.O_WRONLY, 0); err == nil {
			_, err = f.WriteString("1\n")
			_ = f.Close()
		}
		if err == nil {
			logger.Info("IPv6 turned off on the Wi-Fi until the next restart of the camera (network.disable_ipv6)")
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
	logger.Warn("network.disable_ipv6: IPv6 not turned off", "error", err)
}
