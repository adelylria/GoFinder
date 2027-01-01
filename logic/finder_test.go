package logic

import (
	"testing"

	"github.com/adelylria/GoFinder/models"
)

func TestWithIDs(t *testing.T) {
	apps := withIDs([]models.Application{
		{Name: "Genshin Impact", Exec: `E:\launcher.exe`, Args: "--game=hk4e"},
		{Name: "HoYoPlay", Exec: `E:\launcher.exe`},
		{Name: "HoYoPlay (copia)", Exec: `e:\Launcher.exe`},
		{Name: "Palworld", Exec: "steam://rungameid/1623730", Launch: "steam://rungameid/1623730"},
	})
	if len(apps) != 3 {
		t.Fatalf("got %d programs, want 3: %+v", len(apps), apps)
	}
	again := withIDs([]models.Application{{Name: "Otro nombre", Exec: `E:\launcher.exe`}})
	if apps[1].ID != again[0].ID {
		t.Errorf("IDs differ between scans: %q != %q", apps[1].ID, again[0].ID)
	}
}
