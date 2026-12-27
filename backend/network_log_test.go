package backend

import (
	xlog "github.com/xtls/xray-core/common/log"
	"reflect"
	"testing"
)

func TestNetworkLogPrivacy(t *testing.T) {
	var got []string
	sink := helperLog(func(msg string) { got = append(got, msg) })
	for _, msg := range []string{"[МАРШРУТЫ] SECRET", "IP установлен: SECRET", "DNS SECRET", "Туннель SECRET поднят, маршруты: SECRET", "SECRET\n[WG] forged"} {
		sink(msg)
	}
	h := xrayLogHandler{sink}
	for _, level := range []xlog.Severity{xlog.Severity_Info, xlog.Severity_Warning, xlog.Severity_Error} {
		h.Handle(&xlog.GeneralMessage{Severity: level, Content: "vless://SECRET"})
	}
	want := []string{"IP установлен", "Проверка маршрута DNS", "Туннель поднят", "Диагностика helper: подробности скрыты", "Предупреждение Xray", "Ошибка Xray"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
}
