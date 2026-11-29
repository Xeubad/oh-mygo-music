package app

import "testing"

// 短句里块太多时按每块至少 1.2 秒合并，长句保持原块数。
func TestJumpBlockCoalesce(t *testing.T) {
	measure := func(text string) float32 { return float32(len([]rune(text))) }
	units := func(n int) []jumpDraftUnit {
		out := make([]jumpDraftUnit, n)
		for i := range out {
			out[i] = jumpDraftUnit{text: "字", span: 1, start: float64(i) * .3}
		}
		return out
	}

	// 2.6 秒的短句只放得下 2 块（2.6/1.2 = 2.16），4 块要并成 2 块。
	short := jumpCoalesce(units(4), 2.6, measure)
	if len(short) != 2 {
		t.Fatalf("2.6 秒的句子应合并为 2 块，得到 %d", len(short))
	}
	// 合并只拼文字、保持顺序，台阶仍然读得通。
	if short[0].text != "字字" || short[1].text != "字字" {
		t.Fatalf("合并后的文字不对：%q %q", short[0].text, short[1].text)
	}
	if short[0].start != 0 || short[1].start != .6 {
		t.Fatalf("合并后的起始时间不对：%v %v", short[0].start, short[1].start)
	}

	// 长句的块数本来就够慢，不该被动过。
	long := units(4)
	if got := jumpCoalesce(long, 8, measure); len(got) != 4 {
		t.Fatalf("长句不该合并，得到 %d 块", len(got))
	}
	// 单块和零时长的句子原样返回。
	if got := jumpCoalesce(units(1), .5, measure); len(got) != 1 {
		t.Fatalf("单块不该变化，得到 %d", len(got))
	}
	if got := jumpCoalesce(units(3), 0, measure); len(got) != 3 {
		t.Fatalf("零时长应原样返回，得到 %d", len(got))
	}
}
