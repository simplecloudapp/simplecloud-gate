package cloud

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestRecentList(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var answer []string
		var failure error
		var delay time.Duration
		loads := 0
		list := &recentList[string]{load: func(context.Context) ([]string, error) {
			loads++
			time.Sleep(delay)
			return answer, failure
		}}
		check := func(what string, want []string, wantLoads int, wantTime time.Duration) {
			t.Helper()
			start := time.Now()
			if got := list.get(); !slices.Equal(got, want) {
				t.Errorf("%s: got %v, want %v", what, got, want)
			}
			if took := time.Since(start); took != wantTime {
				t.Errorf("%s: took %v, want %v", what, took, wantTime)
			}
			synctest.Wait()
			if loads != wantLoads {
				t.Errorf("%s: loaded %d times, want %d", what, loads, wantLoads)
			}
		}
		answer, delay = []string{"a"}, 100*time.Millisecond
		check("first", []string{"a"}, 1, delay)
		answer = []string{"b"}
		check("still new", []string{"a"}, 1, 0)
		time.Sleep(recentAge)
		check("old", []string{"b"}, 2, delay)

		time.Sleep(recentAge)
		answer, delay = []string{"c"}, 10*time.Second
		check("slow controller", []string{"b"}, 3, recentWait)
		check("still loading", []string{"b"}, 3, 0)
		time.Sleep(delay)
		check("answered later", []string{"c"}, 3, 0)

		time.Sleep(recentAge)
		failure, delay = errors.New("no connection"), 0
		check("controller is down", []string{"c"}, 4, 0)
		check("tries again", []string{"c"}, 5, 0)
	})
}
