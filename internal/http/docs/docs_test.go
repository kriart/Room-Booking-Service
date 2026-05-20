package docs

import (
	"strings"
	"testing"

	"github.com/swaggo/swag"
)

func TestSwaggerInfoRegistered(t *testing.T) {
	t.Parallel()

	if SwaggerInfo.InstanceName() != "swagger" {
		t.Fatalf("instance name = %q", SwaggerInfo.InstanceName())
	}

	doc := SwaggerInfo.ReadDoc()
	if !strings.Contains(doc, `"swagger": "2.0"`) {
		t.Fatalf("unexpected swagger doc: %s", doc)
	}

	if swag.GetSwagger(SwaggerInfo.InstanceName()) == nil {
		t.Fatal("expected swagger info to be registered")
	}
}
