package sealbox

import (
	"context"
	"errors"
)

// Ring is a keyring as Rewrap needs it: what it seals under now, and opening
// under any of its keys (a *Keyring).
type Ring interface {
	Sealer
	Current() int16
}

// Sealed is one stored sealed value: its row's id (as text), the value and
// the key it is under.
type Sealed struct {
	ID     string
	Sealed []byte
	KeyID  int16
}

// Rewrapper is a table of sealed values, as Rewrap reads and writes it.
type Rewrapper interface {
	// NotUnder is one page of the values under a key other than keyID, in id
	// order, after the id after ("" for the first page).
	NotUnder(ctx context.Context, keyID int16, after string, limit int) ([]Sealed, error)
	// Replace writes next in place of the row's value only while it is still
	// old, and reports whether it did: a value changed meanwhile is someone
	// else's and is kept.
	Replace(ctx context.Context, next Sealed, old []byte) (bool, error)
}

// RewrapResult is what Rewrap did: how many values it sealed again under the
// current key, how many were changed by someone meanwhile (and so are under
// it already), and how many did not open, by the key they name (a key the
// keyring was not given), which it left as they were.
type RewrapResult struct {
	Key       int16         `json:"key"`
	Resealed  int           `json:"resealed"`
	Changed   int           `json:"changed_meanwhile"`
	NotOpened map[int16]int `json:"not_opened"`
}

// RewrapPage is how many values Rewrap reads at a time.
const RewrapPage = 200

// Rewrap seals again, under ring's current key, every value src keeps under
// another: the second half of changing a key, once the new key is current
// and the old one among the previous keys. Each value is opened and sealed
// under context(id), the context it was sealed under; the value itself does
// not change. A value that does not open is counted and left.
func Rewrap(ctx context.Context, ring Ring, src Rewrapper, context func(id string) []byte) (RewrapResult, error) {
	if ring == nil {
		return RewrapResult{}, errors.New("sealbox: no keyring to rewrap under")
	}
	res := RewrapResult{Key: ring.Current(), NotOpened: map[int16]int{}}
	after := ""
	for {
		page, err := src.NotUnder(ctx, res.Key, after, RewrapPage)
		if err != nil {
			return res, err
		}
		for _, v := range page {
			after = v.ID
			plain, err := ring.Open(v.Sealed, v.KeyID, context(v.ID))
			if err != nil {
				res.NotOpened[v.KeyID]++
				continue
			}
			sealed, keyID, err := ring.Seal(plain, context(v.ID))
			clear(plain)
			if err != nil {
				return res, err
			}
			ok, err := src.Replace(ctx, Sealed{ID: v.ID, Sealed: sealed, KeyID: keyID}, v.Sealed)
			if err != nil {
				return res, err
			}
			if ok {
				res.Resealed++
			} else {
				res.Changed++
			}
		}
		if len(page) < RewrapPage {
			return res, nil
		}
	}
}
