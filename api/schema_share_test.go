package api_test

import (
	"blockexchange/testutils"
	"blockexchange/types"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
)

func TestSchemaShare(t *testing.T) {
	a := NewTestApi(t)
	user := testutils.CreateUser(a.UserRepo, t, nil)
	schema := testutils.CreateSchema(a.SchemaRepo, t, user, &types.Schema{
		UID:              uuid.NewString(),
		Name:             testutils.CreateName(10),
		ShortDescription: `a <b>"nice"</b> house`,
		SizeX:            10, SizeY: 5, SizeZ: 8,
	})

	get := func(username, name string) *httptest.ResponseRecorder {
		r := mux.SetURLVars(httptest.NewRequest(http.MethodGet, "http://bx.example/schema/"+username+"/"+name, nil),
			map[string]string{"username": username, "name": name})
		w := httptest.NewRecorder()
		a.SchemaShare(w, r)
		return w
	}

	// no screenshot yet: small card
	w := get(user.Name, schema.Name)
	assert.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, w.Header().Get("Content-Type"), "text/html")
	assert.Contains(t, body, `<meta property="og:title" content="`+schema.Name+` by `+user.Name+`">`)
	assert.Contains(t, body, `<meta property="og:description" content="a &lt;b&gt;&#34;nice&#34;&lt;/b&gt; house">`)
	assert.Contains(t, body, `<meta property="og:url" content="http://bx.example/schema/`+user.Name+`/`+schema.Name+`">`)
	assert.Contains(t, body, `<meta name="twitter:card" content="summary">`)
	assert.Contains(t, body, `url=/#/schema/`+user.Name+`/`+schema.Name+`"`)
	assert.NotContains(t, body, "og:image")

	// with screenshot: large image card
	s := testutils.CreateSchemaScreenshot(*a.SchemaScreenshotRepo, t, schema, &types.SchemaScreenshot{
		Kind: types.SchemaScreenshotKindIso0, Type: "image/png", Title: "iso", Data: pngData(t, 10, 10),
	})
	body = get(user.Name, schema.Name).Body.String()
	assert.Contains(t, body, `<meta property="og:image" content="http://bx.example/api/schema/`+schema.UID+`/screenshots/`+s.UID+`">`)
	assert.Contains(t, body, `<meta name="twitter:card" content="summary_large_image">`)

	// unknown schematic: plain redirect
	w = get(user.Name, "does-not-exist")
	assert.Equal(t, http.StatusMovedPermanently, w.Code)
	assert.Equal(t, "/#/schema/"+user.Name+"/does-not-exist", w.Header().Get("Location"))
}
