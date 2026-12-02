package typst

import (
	"runtime"
	"testing"
)

func TestToTypstRootPath(t *testing.T) {
	tests := map[string]string{"/tmp/typst-1.json": "/tmp/typst-1.json"}
	if runtime.GOOS == "windows" {
		tests = map[string]string{`C:\Users\app\AppData\Local\Temp\typst-1.json`: "/Users/app/AppData/Local/Temp/typst-1.json"}
	}

	for path, expected := range tests {
		if actual := toTypstRootPath(path); actual != expected {
			t.Errorf("toTypstRootPath(%q) = %q, expected %q", path, actual, expected)
		}
	}
}
