// Copyright 2026 Jigsaw Operations LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package intra

import (
	"testing"
	"time"

	"golang.getoutline.org/sdk/network"
	"golang.getoutline.org/sdk/transport"
)

type fakeStreamConn struct{ transport.StreamConn }

func (fakeStreamConn) Read(b []byte) (int, error)  { return len(b), nil }
func (fakeStreamConn) Write(b []byte) (int, error) { return len(b), nil }
func (fakeStreamConn) Close() error                { return nil }

type summaryListener chan int64

func (l summaryListener) OnTCPSocketClosed(s *TCPSocketSummary) {
	l <- s.DownloadBytes + s.UploadBytes
}

func TestCloseDuringTransferHasNoRace(t *testing.T) {
	listener := make(summaryListener, 1)
	conn := makeTCPWrapConn(fakeStreamConn{}, &TCPSocketSummary{}, listener, nil)
	started, stop, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 1)
		conn.Read(buf)
		conn.Write(buf)
		close(started)
		for {
			select {
			case <-stop:
				return
			default:
				conn.Read(buf)
				conn.Write(buf)
			}
		}
	}()
	<-started
	conn.Close()
	total := <-listener
	close(stop)
	<-done
	if total < 2 {
		t.Errorf("expected at least 2 bytes, got %d", total)
	}
}

type durationListener chan int32

func (l durationListener) OnTCPSocketClosed(s *TCPSocketSummary) { l <- s.Duration }
func (l durationListener) OnUDPSocketClosed(s *UDPSocketSummary) { l <- s.Duration }

type fakeReceiver struct{ network.PacketResponseReceiver }

func (fakeReceiver) Close() error { return nil }

func TestTCPDurationIsInSeconds(t *testing.T) {
	listener := make(durationListener, 1)
	conn := makeTCPWrapConn(fakeStreamConn{}, &TCPSocketSummary{}, listener, nil)
	conn.beginTime = time.Now().Add(-time.Minute)
	conn.Close()
	if d := <-listener; d != 60 {
		t.Errorf("expected 60 seconds, got %d", d)
	}
}

func TestUDPDurationIsInSeconds(t *testing.T) {
	listener := make(durationListener, 1)
	resp := &dohPacketRespReceiver{
		PacketResponseReceiver: fakeReceiver{},
		stats:                  &tracker{start: time.Now().Add(-time.Minute)},
		listener:               listener,
	}
	resp.Close()
	if d := <-listener; d != 60 {
		t.Errorf("expected 60 seconds, got %d", d)
	}
}
