package runcore

import (
	"os"
	"reflect"
	"testing"
)

func TestNoConnectorsEnv(t *testing.T) {
	t.Setenv(connectorsEnv, "true")
	if got := NoConnectorsEnv(); got != nil {
		t.Errorf("operator's own value: NoConnectorsEnv = %q, want nil", got)
	}
	os.Unsetenv(connectorsEnv) // t.Setenv restores it
	if got, want := NoConnectorsEnv(), []string{"ENABLE_CLAUDEAI_MCP_SERVERS=false"}; !reflect.DeepEqual(got, want) {
		t.Errorf("NoConnectorsEnv = %q, want %q", got, want)
	}
}
