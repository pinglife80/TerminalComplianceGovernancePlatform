package influx

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParseLineProtocolValid_STD_ING_03(t *testing.T) {
	received := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	body := "# comment line\n\n" +
		`cpu,host=edge-01,region=us usage_user=42.5,cores=8i,mem=1024u,healthy=true,note="a \"quote\" and, comma" 1766656800000000000` + "\n" +
		"cpu,host=edge-02 usage_user=1.5\n"
	points, err := Parse([]byte(body), received, "ns")
	if err != nil {
		t.Fatalf("parse line protocol: %v", err)
	}
	if len(points) != 2 {
		t.Fatalf("points=%d, want 2", len(points))
	}
	first := points[0]
	if first.Measurement != "cpu" || first.Tags["host"] != "edge-01" || first.Tags["region"] != "us" {
		t.Fatalf("unexpected first point identity: %+v", first)
	}
	if first.Fields["usage_user"] != 42.5 || first.Fields["cores"] != int64(8) ||
		first.Fields["mem"] != uint64(1024) || first.Fields["healthy"] != true ||
		first.Fields["note"] != `a "quote" and, comma` {
		t.Fatalf("unexpected first point fields: %+v", first.Fields)
	}
	if !first.HasTimestamp || !first.Time.Equal(time.Date(2025, 12, 25, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("unexpected first point time: %+v", first)
	}
	second := points[1]
	if second.HasTimestamp || !second.Time.Equal(received) || second.Fields["usage_user"] != 1.5 ||
		second.Tags["host"] != "edge-02" {
		t.Fatalf("unexpected second point: %+v", second)
	}
}

func TestParseLineProtocolEscapingAndSpecialValues_STD_ING_03(t *testing.T) {
	received := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	body := `my\,metric\ x,tag\ key=val\,ue\=x field\ key="ok",nan=NaN,inf=Inf,ninf=-Inf,t1=T,f1=F,truth=TRUE 1000`
	points, err := Parse([]byte(body), received, "ms")
	if err != nil {
		t.Fatalf("parse escaped line: %v", err)
	}
	if len(points) != 1 {
		t.Fatalf("points=%d, want 1", len(points))
	}
	point := points[0]
	if point.Measurement != "my,metric x" || point.Tags["tag key"] != "val,ue=x" {
		t.Fatalf("unexpected escaping: %+v", point)
	}
	if point.Fields["field key"] != "ok" || point.Fields["nan"] != "NaN" ||
		point.Fields["inf"] != "+Inf" || point.Fields["ninf"] != "-Inf" ||
		point.Fields["t1"] != true || point.Fields["f1"] != false || point.Fields["truth"] != true {
		t.Fatalf("unexpected special fields: %+v", point.Fields)
	}
	if !point.Time.Equal(time.Unix(0, 1000*int64(time.Millisecond)).UTC()) {
		t.Fatalf("precision ms time=%s", point.Time)
	}
}

func TestParseLineProtocolPrecision_STD_ING_03(t *testing.T) {
	received := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	expected := time.Date(2025, 12, 25, 10, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		precision string
		timestamp string
	}{
		"ns": {"", "1766656800000000000"},
		"us": {"us", "1766656800000000"},
		"ms": {"ms", "1766656800000"},
		"s":  {"s", "1766656800"},
		"m":  {"m", "29444280"},
		"h":  {"h", "490738"},
	}
	for name, item := range cases {
		points, err := Parse([]byte("m v=1 "+item.timestamp), received, item.precision)
		if err != nil {
			t.Fatalf("%s: parse failed: %v", name, err)
		}
		if !points[0].Time.Equal(expected) {
			t.Fatalf("%s: time=%s, want %s", name, points[0].Time, expected)
		}
	}
	if _, _, err := NormalizePrecision("day"); err == nil {
		t.Fatal("unsupported precision must be rejected")
	}
	if _, err := Parse([]byte("m v=1 1"), received, "day"); err == nil {
		t.Fatal("invalid precision in Parse must be rejected")
	}
	// 负时间戳与溢出拒绝。
	points, err := Parse([]byte("m v=1 -1000"), received, "ns")
	if err != nil || !points[0].Time.Equal(time.Unix(0, -1000).UTC()) {
		t.Fatalf("negative timestamp failed: points=%+v err=%v", points, err)
	}
	if _, err := Parse([]byte("m v=1 9223372036854775807"), received, "s"); err == nil {
		t.Fatal("timestamp overflow must be rejected")
	}
}

func TestParseLineProtocolFieldTypes_STD_ING_03(t *testing.T) {
	received := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	body := "m f=1.5,neg=-2i,big=18446744073709551615u,sci=1e3,empty=\"\",bool=TRUE"
	points, err := Parse([]byte(body), received, "")
	if err != nil {
		t.Fatalf("parse fields: %v", err)
	}
	fields := points[0].Fields
	if fields["f"] != 1.5 || fields["neg"] != int64(-2) ||
		fields["big"] != uint64(18446744073709551615) || fields["sci"] != 1000.0 ||
		fields["empty"] != "" || fields["bool"] != true {
		t.Fatalf("unexpected fields: %+v", fields)
	}
	if !reflect.DeepEqual(points[0].Tags, map[string]string{}) {
		t.Fatalf("tags must be empty map, got %+v", points[0].Tags)
	}
}

func TestParseLineProtocolRejectsInvalid_STD_ING_03(t *testing.T) {
	received := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	cases := map[string]string{
		"missing fields":          "cpu,host=edge-01",
		"mising fields separator": "cpu,host=edge-01 usage=1 100 extra\n",
		"empty measurement":       ",host=a v=1",
		"empty tag key":           "cpu,=a v=1",
		"tag missing equals":      "cpu,host v=1",
		"empty tag value":         "cpu,host= v=1",
		"duplicate tag":           "cpu,host=a,host=b v=1",
		"empty field key":         "cpu =1",
		"field missing equals":    "cpu value",
		"empty field value":       "cpu v=",
		"duplicate field":         "cpu v=1,v=2",
		"invalid number":          "cpu v=abc",
		"invalid integer":         "cpu v=12xi",
		"invalid unsigned":        "cpu v=-1u",
		"invalid timestamp":       "cpu v=1 tomorrow",
		"trailing data":           "cpu v=1 100 extra",
		"unterminated string":     `cpu note="abc`,
		"trailing escape":         `cpu,host=a\ v=1`,
	}
	for name, body := range cases {
		if points, err := Parse([]byte(body), received, "ns"); err == nil {
			t.Fatalf("%s: expected error, got %+v", name, points)
		} else if !strings.Contains(err.Error(), "line 1") {
			t.Fatalf("%s: error must include line number, got %v", name, err)
		}
	}
	tooManyTags := "cpu" + strings.Repeat(",t=v", 129) + " f=1"
	if _, err := Parse([]byte(tooManyTags), received, "ns"); err == nil {
		t.Fatal("too many tags must be rejected")
	}
	tooManyFields := "cpu " + strings.Join(makeFields(257), ",")
	if _, err := Parse([]byte(tooManyFields), received, "ns"); err == nil {
		t.Fatal("too many fields must be rejected")
	}
	longLine := "cpu note=\"" + strings.Repeat("a", maxLineLength) + "\""
	if _, err := Parse([]byte(longLine), received, "ns"); err == nil {
		t.Fatal("overlong line must be rejected")
	}
	longString := "cpu note=\"" + strings.Repeat("a", maxStringLength+1) + "\""
	if _, err := Parse([]byte(longString), received, "ns"); err == nil {
		t.Fatal("overlong string field must be rejected")
	}
	manyLines := strings.Repeat("m v=1\n", maxLines+1)
	if _, err := Parse([]byte(manyLines), received, "ns"); err == nil {
		t.Fatal("too many lines must be rejected")
	}
}

func makeFields(count int) []string {
	result := make([]string, 0, count)
	for index := 0; index < count; index++ {
		result = append(result, "f"+strconv.Itoa(index)+"=1")
	}
	return result
}
