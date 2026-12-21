package config

import "testing"

func TestLoadUploadDir(t *testing.T) {
	t.Setenv("UPLOAD_DIR", "")
	cfg := Load()
	if cfg.UploadDir != "data/uploads" {
		t.Fatalf("default upload dir = %q, want data/uploads", cfg.UploadDir)
	}

	t.Setenv("UPLOAD_DIR", "/data/uploads")
	cfg = Load()
	if cfg.UploadDir != "/data/uploads" {
		t.Fatalf("upload dir = %q, want /data/uploads", cfg.UploadDir)
	}
}
