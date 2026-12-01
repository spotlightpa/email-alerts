package emailalerts

import (
	"log"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/carlmjohnson/requests"
	"github.com/carlmjohnson/requests/reqtest"
	"github.com/earthboundkid/assert"
	"github.com/earthboundkid/hmacsig"
	"github.com/spotlightpa/email-alerts/pkg/activecampaign"
	"github.com/spotlightpa/email-alerts/pkg/kickbox"
	"github.com/spotlightpa/email-alerts/pkg/maxmind"
)

func TestEndToEnd(t *testing.T) {
	cl := http.Client{Transport: reqtest.Replay("testdata")}
	app := appEnv{
		l:      log.Default(),
		kb:     kickbox.New("", log.Default(), &cl),
		ac:     activecampaign.New("", "", &cl),
		maxcl:  maxmind.New("", "", &cl, log.Default()),
		signer: hmacsig.NewSigner("abc123"),
	}

	var token string
	rb := requests.New(reqtest.Server(httptest.NewTestServer(t, app.routes())))

	assert.Run(t, "fail if no JSON", func(be assert.TB) {
		err := rb.Clone().
			Path("/api/verify-subscribe").
			BodyJSON(nil).
			CheckStatus(400).
			Fetch(t.Context())
		be.NilError(err)
	}).Run("fail if no token", func(be assert.TB) {
		var res any
		err := rb.Clone().
			Path("/api/verify-subscribe").
			BodyJSON(map[string]any{
				"EMAIL": "x@y.com",
			}).
			CheckStatus(400).
			ToJSON(&res).
			Fetch(t.Context())
		be.NilError(err)
	}).Run("get a token", func(be assert.TB) {
		var data struct {
			Data string
		}
		err := rb.Clone().
			Path("/api/token").
			ToJSON(&data).
			Fetch(t.Context())
		be.NilError(err)
		be.Match(data.Data, `\.`)
		token = data.Data
	}).Run("use token for request", func(be assert.TB) {
		var res any
		err := rb.Clone().
			Path("/api/verify-subscribe").
			BodyJSON(map[string]any{
				"EMAIL": "x@y.com",
				"token": token,
			}).
			CheckStatus(200).
			ToJSON(&res).
			Fetch(t.Context())
		be.NilError(err)
	}).Run("fail if no JSON", func(be assert.TB) {
		err := rb.Clone().
			Path("/api/list-add").
			BodyJSON(nil).
			CheckStatus(400).
			Fetch(t.Context())
		be.NilError(err)
	}).Run("fail if no signature", func(be assert.TB) {
		var res any
		err := rb.Clone().
			Path("/api/list-add").
			BodyJSON("abc.123").
			CheckStatus(400).
			ToJSON(&res).
			Fetch(t.Context())
		be.NilError(err)
	}).Run("fail future messages", func(be assert.TB) {
		msg := hmacsig.Message{CreatedAt: time.Now().AddDate(1, 0, 0), ExpiresAt: time.Now().Add(5 * time.Minute)}
		msg.Encode(ListAdd{
			EmailAddress: "john@doe.org",
		})
		signedMsg := app.signer.Sign(msg)
		var res any
		err := rb.Clone().
			Path("/api/list-add").
			BodyJSON(signedMsg).
			CheckStatus(400).
			ToJSON(&res).
			Fetch(t.Context())
		be.NilError(err)
	}).Run("fail old messages", func(be assert.TB) {
		msg := hmacsig.NewMessage(time.Now().AddDate(0, 0, -1))
		msg.Encode(ListAdd{
			EmailAddress: "john@doe.org",
		})
		signedMsg := app.signer.Sign(msg)
		var res any
		err := rb.Clone().
			Path("/api/list-add").
			BodyJSON(signedMsg).
			CheckStatus(400).
			ToJSON(&res).
			Fetch(t.Context())
		be.NilError(err)
	}).Run("accept a signed, current message", func(be assert.TB) {
		msg := hmacsig.NewMessage(time.Now())
		msg.Encode(ListAdd{
			EmailAddress: "john@doe.org",
		})
		signedMsg := app.signer.Sign(msg)
		var res any
		err := rb.Clone().
			Path("/api/list-add").
			BodyJSON(signedMsg).
			CheckStatus(200).
			ToJSON(&res).
			Fetch(t.Context())
		be.NilError(err)
	})
}
