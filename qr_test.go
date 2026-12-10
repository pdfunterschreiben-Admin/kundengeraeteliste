package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestQRSVG(t *testing.T) {
	for _, s := range []string{"HALLO", strings.Repeat("a", 20), strings.Repeat("b", 33), strings.Repeat("c", 50), strings.Repeat("d", 70), strings.Repeat("e", 90), AppLink} {
		svg, err := QRSVG(s)
		if err != nil {
			t.Fatal(err)
		}
		if d := os.Getenv("KGL_QR_AUSGABE"); d != "" {
			os.WriteFile(d+"/"+fmt.Sprint(len(s))+".svg", []byte(svg), 0o644)
		}
	}
}
