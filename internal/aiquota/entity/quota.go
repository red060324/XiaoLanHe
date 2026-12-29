// Package entity defines the public AI admission policy. Its units are
// HTTP requests, independent of the number of model or retrieval calls.
package entity

import (
	"crypto/hmac"
	"crypto/sha256"
	"net/netip"
	"strconv"
	"time"
)

type Kind uint8

const (
	Chat Kind = iota + 1
	Title
	Search
	MaxConcurrent  = 4
	GroupPerMinute = 60
	ReserveTimeout = 500 * time.Millisecond
)

func (k Kind) String() string {
	switch k {
	case Chat:
		return "chat"
	case Title:
		return "title"
	case Search:
		return "search"
	}
	return ""
}

type Result string

const (
	Allowed     Result = "allowed"
	Minute      Result = "minute"
	Day         Result = "day"
	Concurrency Result = "concurrency"
	Capacity    Result = "capacity"
	Unavailable Result = "unavailable"
	// Uncertain is a storage failure after submission. The write might have committed.
	Uncertain Result = "uncertain"
)

type Decision struct {
	Result     Result
	RetryAfter int
}

var beijing = time.FixedZone("UTC+8", 8*60*60)

func Decide(r Result, now time.Time) Decision {
	t := now.In(beijing)
	seconds := 1
	switch r {
	case Allowed:
		seconds = 0
	case Minute, Capacity:
		seconds = 60 - t.Second()
	case Day:
		seconds = 86400 - (t.Hour()*3600 + t.Minute()*60 + t.Second())
	}
	return Decision{Result: r, RetryAfter: seconds}
}

type Limits struct{ Minute, Day, Concurrent int }
type Digest [sha256.Size]byte

// Bucket is the only identity crossing the storage boundary. Day represents
// the local calendar date at midnight UTC for PostgreSQL's DATE codec.
type Bucket struct {
	Kind   Kind
	Digest Digest
	At     time.Time
	Day    time.Time
	Minute int
	Limits Limits
}

func date(t time.Time) time.Time {
	y, m, d := t.In(beijing).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func DeleteBefore(t time.Time) time.Time {
	local := t.In(beijing)
	if local.Hour() == 0 && local.Minute() == 0 {
		return date(t).AddDate(0, 0, -1)
	}
	return date(t)
}

// NewBucket returns a daily storage key and an independent in-flight key.
// The latter deliberately survives midnight while a stream is still open.
func NewBucket(secret [32]byte, k Kind, user int64, ip netip.Addr, at time.Time) (Bucket, Digest) {
	principal := "guest:unknown"
	limits := Limits{Minute: 6, Day: 30, Concurrent: 1}
	if user > 0 {
		principal = "account:" + strconv.FormatInt(user, 10)
		limits = Limits{Minute: 12, Day: 120, Concurrent: 2}
	} else if ip = ip.Unmap(); ip.IsValid() && !ip.IsUnspecified() && ip.Zone() == "" {
		principal = "guest:" + ip.String()
	}
	day := date(at)
	local := at.In(beijing)
	sum := func(namespace string) Digest {
		h := hmac.New(sha256.New, secret[:])
		h.Write([]byte("xlh.ai.v1\x00" + namespace + "\x00" + k.String() + "\x00" + principal))
		return Digest(h.Sum(nil))
	}
	return Bucket{Kind: k, Digest: sum(day.Format("2006-01-02")), Day: day, Minute: local.Hour()*60 + local.Minute(), At: at, Limits: limits}, sum("flight")
}
