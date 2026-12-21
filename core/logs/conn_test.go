// Copyright 2014 beego Author. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package logs

import (
	"fmt"
	"net"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/kumo-go/meego/test/testutil"
)

// ConnTCPListener takes a TCP listener and accepts n TCP connections
// Returns connections using connChan
func connTCPListener(t *testing.T, n int, ln net.Listener, connChan chan<- net.Conn) {
	// Listen and accept n incoming connections
	for i := 0; i < n; i++ {
		conn, err := ln.Accept()
		if err != nil {
			t.Log("Error accepting connection: ", err.Error())
			os.Exit(1)
		}

		// Send accepted connection to channel
		connChan <- conn
	}
	ln.Close()
	close(connChan)
}

func TestConn(t *testing.T) {
	testutil.RequireIntegration(t)
	log := NewLogger(1000)
	log.SetLogger("conn", `{"net":"tcp","addr":":7020"}`)
	log.Informational("informational")
}

func TestReconnect(t *testing.T) {
	newConns := make(chan net.Conn)
	connNum := 3
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go connTCPListener(t, connNum, ln, newConns)

	log := NewLogger(1000)
	log.SetPrefix("test")
	log.SetLogger(AdapterConn, fmt.Sprintf(`{"net":"tcp","reconnect":true,"level":6,"addr":"%s"}`, ln.Addr().String()))
	log.Informational("informational 1")

	first := <-newConns
	first.Close()

	log.Informational("informational 2")

	select {
	case second := <-newConns:
		second.Close()
	case <-time.After(2 * time.Second):
		t.Error("Did not reconnect")
	}
}

func TestConnWriter_Format(t *testing.T) {
	lg := &LogMsg{
		Level:      LevelDebug,
		Msg:        "Hello, world",
		When:       time.Date(2020, 9, 19, 20, 12, 37, 9, time.UTC),
		FilePath:   "/user/home/main.go",
		LineNumber: 13,
		Prefix:     "Cus",
	}
	cw := NewConn().(*connWriter)
	res := cw.Format(lg)
	assert.Equal(t, "[D] Cus Hello, world", res)
}
