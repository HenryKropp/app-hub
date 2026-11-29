package engine

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

// fakePorteiro answers CONNECT like the porteiro's way in: only with the
// token, then it echoes. It reports each target it was asked for.
func fakePorteiro(t *testing.T, token string) (addr string, asked chan string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	asked = make(chan string, 10)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				br := bufio.NewReader(c)
				req, err := http.ReadRequest(br)
				if err != nil {
					return
				}
				asked <- req.Method + " " + req.Host
				if req.Header.Get("X-Ziv-Token") != token {
					io.WriteString(c, "HTTP/1.1 403 Forbidden\r\n\r\n")
					return
				}
				io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\n")
				io.Copy(c, br)
			}()
		}
	}()
	return l.Addr().String(), asked
}

func TestEntradaTunnel(t *testing.T) {
	addr, asked := fakePorteiro(t, "tok")
	e := &Entradas{Addr: addr, Token: func() (string, error) { return "tok", nil }}
	defer e.CloseAll()
	port, err := e.Port(context.Background(), "c1", "10.89.0.5", 8080)
	if err != nil || port == 0 {
		t.Fatalf("%d %v", port, err)
	}
	if again, _ := e.Port(context.Background(), "c1", "10.89.0.5", 8080); again != port {
		t.Fatalf("a box keeps its port: %d %d", port, again)
	}
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	io.WriteString(c, "ola")
	b := make([]byte, 3)
	if _, err := io.ReadFull(c, b); err != nil || string(b) != "ola" {
		t.Fatalf("%q %v", b, err)
	}
	if got := <-asked; got != "CONNECT 10.89.0.5:8080" {
		t.Fatalf("asked %q", got)
	}
	e.Close("c1")
	if _, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second); err == nil {
		t.Fatal("closed entry still listening")
	}
}

func TestEntradaWrongTokenCloses(t *testing.T) {
	addr, _ := fakePorteiro(t, "tok")
	e := &Entradas{Addr: addr, Token: func() (string, error) { return "outro", nil }}
	defer e.CloseAll()
	port, _ := e.Port(context.Background(), "c1", "10.89.0.5", 8080)
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	io.WriteString(c, "ola")
	if n, _ := c.Read(make([]byte, 3)); n != 0 {
		t.Fatal("refused tunnel still carried data")
	}
}

const inspectBlocked = `[{"State":{"Running":true,"ExitCode":0},
 "Config":{"Labels":{"ziv.app":"1","ziv.entrada":"porteiro","ziv.port":"8080"}},
 "NetworkSettings":{"Ports":{},"Networks":{"ziv-apps-1":{"IPAddress":"10.89.0.5"}}}}]`

func TestInspectUsesEntrada(t *testing.T) {
	addr, asked := fakePorteiro(t, "tok")
	p := NewPodman("")
	p.entradas = &Entradas{Addr: addr, Token: func() (string, error) { return "tok", nil }}
	defer p.entradas.CloseAll()
	st, err := p.stateOf(context.Background(), "c1", []byte(inspectBlocked))
	if err != nil || !st.Running || st.HostPort == 0 || st.IP != "10.89.0.5" {
		t.Fatalf("%+v %v", st, err)
	}
	c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", st.HostPort))
	if err != nil {
		t.Fatal(err)
	}
	c.Write([]byte("x"))
	c.Close()
	if got := <-asked; got != "CONNECT 10.89.0.5:8080" {
		t.Fatalf("asked %q", got)
	}
	// A box without the label keeps its published port.
	plain := `[{"State":{"Running":true},"Config":{"Labels":{"ziv.app":"1"}},
	 "NetworkSettings":{"Ports":{"8080/tcp":[{"HostPort":"41000"}]},"Networks":{"ziv-apps-1":{"IPAddress":"10.89.0.6"}}}}]`
	if st, _ := p.stateOf(context.Background(), "c2", []byte(plain)); st.HostPort != 41000 || st.IP != "10.89.0.6" {
		t.Fatalf("%+v", st)
	}
}
