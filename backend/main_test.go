package main

import "testing"

func TestRejectExampleSecret(t *testing.T) {
	for _, bad := range []string{
		"ci-e2e-secret-2026-enveloppe",
		"ci-lighthouse-secret-2026-enveloppe",
		"remplace_moi_par_une_chaine_aleatoire_longue",
		"changeme",
		"CHANGE-ME",
		"session-secret",
	} {
		if !isExampleSecret(bad) {
			t.Fatalf("expected %q to be refused", bad)
		}
	}
	for _, good := range []string{
		"",
		"8f3c1d0a9b7e4f25a6c8d1e3b5f7a9c2",
		"mon-secret-tres-personnel-2026",
	} {
		if isExampleSecret(good) {
			t.Fatalf("expected %q to be accepted", good)
		}
	}
}
