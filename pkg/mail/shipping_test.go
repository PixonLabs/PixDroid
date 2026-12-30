package mail

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/JoyBoy0110/pixdroid/pkg/config"
)

func TestShippingReadsWholeMails(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	go fakeIMAP(t, b)
	_ = a.SetDeadline(time.Now().Add(5 * time.Second))
	got, err := shippingOver(a, config.EmailConfig{Username: "me@example.com", Password: "p"}, time.Now(), 1)
	if err != nil || len(got) != 1 || got[0].UID != 7 || got[0].Subject != "Sale" {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestShippingReadsAllMailsWithOneFetch(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	fetches := make(chan string, 20)
	go func() {
		r := bufio.NewReader(b)
		fmt.Fprint(b, "* OK ready\r\n")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			tag, cmd, _ := strings.Cut(strings.TrimSpace(line), " ")
			switch {
			case strings.HasPrefix(cmd, "UID SEARCH"):
				fmt.Fprint(b, "* SEARCH 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21\r\n")
			case strings.HasPrefix(cmd, "UID FETCH"):
				fetches <- cmd
				for i, id := range strings.Split(strings.Fields(cmd)[2], ",") {
					if i%2 == 0 { // servers put the UID before or after the message
						fmt.Fprintf(b, "* 1 FETCH (UID %s BODY[]<0> {%d}\r\n%s)\r\n", id, len(plainMail), plainMail)
					} else {
						fmt.Fprintf(b, "* 1 FETCH (BODY[]<0> {%d}\r\n%s UID %s)\r\n", len(plainMail), plainMail, id)
					}
				}
				fmt.Fprint(b, "* 2 FETCH (FLAGS (\\Seen))\r\n")
			}
			fmt.Fprintf(b, "%s OK done\r\n", tag)
		}
	}()
	_ = a.SetDeadline(time.Now().Add(5 * time.Second))
	got, err := shippingOver(a, config.EmailConfig{Username: "me@example.com", Password: "p"}, time.Now(), 20)
	if err != nil || len(got) != 20 || got[0].UID != 21 || got[19].UID != 2 || len(fetches) != 1 {
		t.Fatalf("%v: %d mails, %d fetches", err, len(got), len(fetches))
	}
	if cmd := <-fetches; !strings.Contains(cmd, "BODY.PEEK[]<0.200000>") {
		t.Fatal(cmd)
	}
}

func TestParseFullKeepsTextOfACutOffMail(t *testing.T) {
	head := "Subject: Shipped\r\nContent-Type: multipart/mixed; boundary=YY\r\n\r\n--YY\r\nContent-Type: multipart/alternative; boundary=ZZ\r\n\r\n--ZZ\r\nContent-Type: text/plain\r\n"
	pdf := "\r\n--ZZ--\r\n--YY\r\nContent-Type: application/pdf; name=a.pdf\r\nContent-Transfer-Encoding: base64\r\n\r\n" + strings.Repeat("QUJD", 100)
	for name, raw := range map[string]string{
		"cut attachment":  head + "\r\nTracking RR123456785IL" + pdf[:len(pdf)-3],
		"cut plain text":  head + "\r\nTracking RR123456785IL and then mo",
		"cut base64 text": head + "Content-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString([]byte("Tracking RR123456785IL and then more"))[:41],
	} {
		f, err := ParseFull(raw, false, 1)
		if err != nil || f.Subject != "Shipped" || !strings.Contains(f.Text, "Tracking RR123456785IL") {
			t.Errorf("%s: %v %+v", name, err, f)
		}
	}
}

func TestAtMostSixMailConnections(t *testing.T) {
	entered, release := make(chan struct{}, 20), make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = withSecret(config.EmailConfig{}, func(config.EmailConfig) error {
				entered <- struct{}{}
				<-release
				return nil
			})
		}()
	}
	for i := 0; i < 6; i++ {
		<-entered
	}
	select {
	case <-entered:
		t.Error("a seventh connection was let in")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	wg.Wait()
}
