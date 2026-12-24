package main

// Revue V19 (lot A), E1-16 : le branchement du contrôle d'image du gardien de
// hlcamd (main.go) n'avait aucun essai.

import (
	"context"
	"errors"
	"testing"
)

func TestControleDImageDuGardien(t *testing.T) {
	sansImage := errors.New("aucune image")
	for _, tc := range []struct {
		nom            string
		ferme, fermeEn bool // cache fermé avant le contrôle ; fermé pendant
		verdict        error
		sonde          bool // la sonde vidéo doit être appelée
		want           error
	}{
		{"cache ouvert, image", false, false, nil, true, nil},
		{"cache ouvert, pas d'image", false, false, sansImage, true, sansImage},
		{"cache fermé : rien à voir, pas de sonde", true, false, sansImage, false, nil},
		{"cache fermé pendant le contrôle : pas une panne", false, true, sansImage, true, nil},
		{"cache fermé pendant le contrôle, image vue avant", false, true, nil, true, nil},
	} {
		ferme, sondee := tc.ferme, false
		check := pictureCheck(func() bool { return ferme }, func(context.Context) error {
			sondee = true
			ferme = ferme || tc.fermeEn
			return tc.verdict
		})
		if err := check(context.Background()); !errors.Is(err, tc.want) || (err == nil) != (tc.want == nil) {
			t.Errorf("%s : %v, attendu %v", tc.nom, err, tc.want)
		}
		if sondee != tc.sonde {
			t.Errorf("%s : sonde appelée = %v", tc.nom, sondee)
		}
	}
}
