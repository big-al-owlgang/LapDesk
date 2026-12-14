package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestExtensionIdentity(t *testing.T) {
	b, err := os.ReadFile("../Companion/manifest.json")
	check(t, err)
	var manifest struct{ Key string }
	check(t, json.Unmarshal(b, &manifest))
	k, err := base64.StdEncoding.DecodeString(manifest.Key)
	check(t, err)
	digest := sha256.Sum256(k)
	id := "chrome-extension://"
	for _, c := range hex.EncodeToString(digest[:16]) {
		id += string("abcdefghijklmnop"[strings.IndexRune("0123456789abcdef", c)])
	}
	if id != companionOrigin {
		t.Fatal(id)
	}
}
func TestCompanionPrivacyAndExpiry(t *testing.T) {
	c := companion{sessions: make(map[string]presence)}
	post := func(origin, body string, code int) {
		t.Helper()
		r := httptest.NewRequest("POST", "/v1/presence", strings.NewReader(body))
		r.Host = companionAddress
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Lapdesk-Companion", "1")
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatal(w.Code, body)
		}
	}
	const payload = `{"id":"0000000000000000000000000000000a","open":true}`
	post("", payload, 403)
	post("https://app.dataannotation.tech", payload, 403)
	post(companionOrigin, payload+payload, 403)
	post(companionOrigin, `{"id":"0000000000000000000000000000000a","open":true,"url":"reject"}`, 400)
	post(companionOrigin, `{"open":true}`, 400)
	post(companionOrigin, "", 200)
	if len(c.sessions) != 0 {
		t.Fatal("unexpected session")
	}
	post(companionOrigin, payload, 204)
	post(companionOrigin, `{"id":"0000000000000000000000000000000b","open":false}`, 204)
	if connected, open := c.state(time.Now()); !connected || !open {
		t.Fatal("second browser hid first")
	}
	post(companionOrigin, strings.Replace(payload, "true", "false", 1), 204)
	if connected, open := c.state(time.Now()); !connected || open {
		t.Fatal("last tab did not clear")
	}
	post(companionOrigin, payload, 204)
	if connected, open := c.state(time.Now().Add(companionTTL)); connected || open {
		t.Fatal("stale presence")
	}
}

// The integration driver starts the receiver and uses synthetic browser pages.
func TestLiveCompanion(t *testing.T) {
	if os.Getenv("LAPDESK_COMPANION_TEST") != "1" {
		t.Skip("run test_companion.py")
	}
	c, err := listenCompanion()
	check(t, err)
	defer c.server.Close()
	fmt.Println("listening")
	deadline := time.Now().Add(40 * time.Second)
	heartbeat := os.Getenv("LAPDESK_HEARTBEAT_TEST") == "1"
	if heartbeat {
		deadline = deadline.Add(100 * time.Second)
	}
	for _, want := range []bool{false, true, false} {
		for {
			if time.Now().After(deadline) {
				t.Fatalf("expected presence %t", want)
			}
			if connected, open := c.state(time.Now()); connected && open == want {
				break
			}
			time.Sleep(40 * time.Millisecond)
		}
		fmt.Printf("open=%t\n", want)
		if heartbeat && want {
			end := time.Now().Add(92 * time.Second)
			for time.Now().Before(end) {
				if _, open := c.state(time.Now()); !open {
					t.Fatal("lost background tab before close")
				}
				time.Sleep(100 * time.Millisecond)
			}
			fmt.Println("background detection remained live beyond 90s")
		}
	}
	// Keep listening until the driver has checked the final response.
	var done [1]byte
	_, err = os.Stdin.Read(done[:])
	check(t, err)
}
