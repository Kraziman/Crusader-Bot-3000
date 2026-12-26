package main

import (
	"context"
	"fmt"
	d "github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/rest"
	"os"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

type idleGateway struct{ gateway.Gateway }

func (idleGateway) Status() gateway.Status { return gateway.StatusReady }
func usage(t *testing.T) (float64, float64) {
	var r syscall.Rusage
	if syscall.Getrusage(syscall.RUSAGE_SELF, &r) != nil {
		t.Fatal("getrusage")
	}
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		t.Fatal(err)
	}
	var kb int
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			fmt.Sscanf(line, "VmRSS: %d", &kb)
		}
	}
	if kb == 0 {
		t.Fatal("missing RSS")
	}
	return float64(kb) / 1024, float64(r.Utime.Nano()+r.Stime.Nano()) / 1e9
}
func TestOfflineProfile(t *testing.T) {
	if os.Getenv("CB_PROFILE") != "1" {
		t.Skip("release profile only")
	}
	runtime.GOMAXPROCS(1)
	s, _ := fixture(t)
	s.empty = map[ID]time.Time{}
	s.c.Gateway = idleGateway{}
	s.put("cfg:activity", "5")
	s.cool("reconcile", 3600)
	for i := 1; i <= 30; i++ {
		s.count(fmt.Sprint(i), "5", 1, 0)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.clean(ctx)
	go s.background(ctx)
	time.Sleep(3 * time.Second)
	idle, cpu := usage(t)
	start := time.Now()
	time.Sleep(10 * time.Minute)
	_, after := usage(t)
	pct := (after - cpu) * 100 / time.Since(start).Seconds()
	lat := make([]time.Duration, 1000)
	peak := idle
	for i := range lat {
		begin := time.Now()
		s.run(call{u: ID(1 + i%30)}, "profile", "")
		lat[i] = time.Since(begin)
		if i%25 == 0 {
			mem, _ := usage(t)
			peak = max(peak, mem)
		}
	}
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	t.Logf("Offline simulated guild, 30 profiles, 1000 profile lookups. Idle %.2f MiB, sampled peak %.2f MiB, 10-minute CPU %.3f%%, p95 %v", idle, peak, pct, lat[949])
	if idle > 64 || peak > 128 || pct >= 1 || lat[949] > 250*time.Millisecond {
		t.Error("profile exceeded target")
	}
}

func (f *fake) GetGuildChannels(g ID, opts ...rest.RequestOpt) ([]d.GuildChannel, error) {
	return nil, nil
}
