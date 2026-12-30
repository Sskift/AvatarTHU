package app

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Only the enrolled student's group rows drive requirements. The complete
// catalogue also contains tracks for other students (e.g. language levels).
type graduationInput struct {
	Year, School, Major, Term                              string
	Required, Recorded                                     float64
	Groups                                                 []graduationGroup
	Passed                                                 []graduationCourse
	Current                                                []string
	Catalog                                                map[string][]string
	Relations                                              []graduationRelation
	Missing                                                []string
	PlanID, HandbookID, RelationID, PolicyID, RelationDate string
	Rule                                                   string
	Excerpts                                               []graduationExcerpt
}

type graduationExcerpt struct {
	Source string `json:"source"`
	Text   string `json:"text"`
	Page   int    `json:"page"`
}

type graduationCourse struct {
	Code, Name string
	Credits    float64
	State      string // passed, exempt, selected or missing. Never a raw grade.
}

type graduationRelation struct {
	From, To, Name string
	Credits        float64
	Page           int
}

type graduationGroup struct {
	Name               string
	Required, Recorded float64
	Count, Completed   int
	Met                bool
	Courses            []graduationCourse
}

var academicCode = regexp.MustCompile(`^[A-Za-z0-9_-]{4,24}$`)
var academicFile = regexp.MustCompile(`^[A-Za-z0-9_-]{1,180}$`)

const graduationPlanURL = "https://zhjw.cic.tsinghua.edu.cn/jhBks.by_fascjgmxb_gr.do?url=/jhBks.by_fascjgmxb_gr.do&xsViewFlag=pyfa&m=queryFaScjgmx_gr&pathContent=培养方案完成情况"
const graduationGradeURL = "https://zhjw.cic.tsinghua.edu.cn/cj.cjCjbAll.do?url=/cj.cjCjbAll.do&m=bks_yxkccj"
const graduationPolicyURL = "https://info.tsinghua.edu.cn/f/info/xxfb_fg/xnzx/template/detail?xxid=8424048dab8cc3bdca674ec7d272dcec"

func (in graduationInput) sources() []M {
	var sources []M
	add := func(name, url string) { sources = append(sources, M{"name": name, "url": url}) }
	add("培养方案完成情况", graduationPlanURL)
	add("全部成绩", graduationGradeURL)
	add("本学期课表", "https://zhjw.cic.tsinghua.edu.cn/portal3rd.do?url=/portal3rd.do&m=bks_yjkbSearch")
	add("网络学堂", "https://learn.tsinghua.edu.cn/f/wlxt/index/course/student/")
	if academicFile.MatchString(in.PlanID) {
		add("主修课组目录", "https://zhjw.cic.tsinghua.edu.cn/jhBks.vjhBksPyfakzbBs.do?m=pyfakzFrame&fajhh="+in.PlanID+"&theModule=pyfa")
	}
	add("历年培养方案", "https://info.tsinghua.edu.cn/f/info/xxfb_fg/xnzx/template/detail?xxid=3428ae959bf3420e8b2d12ca428d5c75")
	add("课程替代办理流程", graduationPolicyURL)
	for _, f := range [][2]string{{in.Year + " 级培养方案", in.HandbookID}, {"课程替代关系 " + in.RelationDate, in.RelationID}, {"课程学分替代管理办法", in.PolicyID}} {
		if academicFile.MatchString(f[1]) {
			add(f[0], "https://info.tsinghua.edu.cn/f/wj/openNewWindow?fileId="+f[1])
		}
	}
	return sources
}

func (in graduationInput) audit() M {
	ensure(in.Major != "" && in.School != "" && regexp.MustCompile(`^20[0-9]{2}$`).MatchString(in.Year) &&
		in.Required > 0 && in.Recorded >= 0 && len(in.Groups) > 0 && len(in.Passed) > 0, "缺少主修方案、课组或已修成绩，未更新上次核对")
	warnings := slices.Clone(in.Missing)
	if len(in.Current) == 0 {
		warnings = append(warnings, "本学期选课未核实，未将仅标注选课的课程计入本学期。")
	}
	if len(in.Catalog) == 0 {
		warnings = append(warnings, "完整课组目录缺失，无法排除其他选课或替代关系。")
	}
	if !academicFile.MatchString(in.RelationID) {
		in.Relations = nil
	}
	if len(in.Relations) == 0 {
		warnings = append(warnings, "未取得有效的教务处替代表，缺口需人工复核。")
	}
	if !academicFile.MatchString(in.HandbookID) {
		warnings = append(warnings, "未定位该年级培养方案附件，按个人教务课组核对。")
	}
	for _, e := range in.Excerpts {
		ensure((e.Source == "年级培养方案" || e.Source == "主修专业培养方案" || e.Source == "课程学分替代管理办法") && e.Page > 0 && len(e.Text) <= 6000, "文件摘录无效")
	}
	// Keep one record per course across multiple attempts, track memberships
	// and cross-semester registrations. Credit is never inferred from the title.
	passed := map[string]graduationCourse{}
	for _, c := range in.Passed {
		ensure(academicCode.MatchString(c.Code) && c.Name != "" && c.Credits >= 0 && (c.State == "passed" || c.State == "exempt"), "成绩记录无法核实")
		if old, ok := passed[c.Code]; ok {
			ensure(old.Credits == c.Credits, "重复修读学分不同，请核对成绩单")
		}
		passed[c.Code] = c
	}
	enrolled := map[string]bool{}
	for _, code := range in.Current {
		ensure(academicCode.MatchString(code), "本学期课号无效")
		enrolled[code] = true
	}
	official := map[string]bool{}
	credits := map[string]float64{}
	for _, g := range in.Groups {
		for _, c := range g.Courses {
			value, exists := credits[c.Code]
			ensure(!exists || c.Credits == value, "同一课号的课组学分不同，请核对课程 "+c.Code)
			credits[c.Code] = c.Credits
			if c.State == "passed" || c.State == "exempt" {
				official[c.Code] = true
			}
		}
	}
	type tally struct {
		credits float64
		count   int
	}
	var earned, term, thesis, base float64
	var groups, ledger, alternatives []M
	transfers := map[string][]M{}
	seen := map[string]bool{}
	ignore := map[string]bool{}
	for _, g := range in.Groups {
		ensure(g.Name != "" && g.Required >= 0 && g.Recorded >= 0 && g.Count >= 0 && g.Completed >= 0, "课组要求无效")
		// A name may be shared by two rows with different credit/count rules.
		// Check each row, while the degree-wide ledger stays unique by code.
		var got, now, later, reported tally
		var items []M
		members := map[string]bool{}
		for _, c := range g.Courses {
			ensure(academicCode.MatchString(c.Code) && c.Credits >= 0 && c.Name != "", "培养方案课程记录无效")
			if members[c.Code] {
				continue
			}
			members[c.Code] = true
			actual, ok := passed[c.Code]
			inGroup := c.State == "passed" || c.State == "exempt"
			if inGroup {
				reported.count++
				reported.credits += c.Credits
			}
			if ok {
				ensure(c.Credits == actual.Credits, "成绩与方案学分不一致，请核实课程 "+c.Code)
			}
			var state string
			switch {
			case ok || inGroup:
				got.credits += c.Credits
				got.count++
				state = "已修"
				if actual.State == "exempt" || c.State == "exempt" {
					state = "免修"
				}
				if !inGroup {
					state += " · 待同步"
				}
				if !ok {
					state = "方案已计 · 成绩待核"
				}
			case official[c.Code]:
				continue
			case enrolled[c.Code] && strings.Contains(c.Name, "综合论文训练"):
				state = "论文通过后"
				later.credits += c.Credits
				later.count++
			case enrolled[c.Code]:
				state = "本学期"
				now.credits += c.Credits
				now.count++
			case c.State == "selected":
				state = "学期待核"
			default:
				continue
			}
			row := M{"code": c.Code, "name": c.Name, "credits": c.Credits, "state": state}
			items = append(items, row)
			if seen[c.Code] {
				continue
			}
			seen[c.Code] = true
			ledger = append(ledger, row)
			switch state {
			case "本学期":
				term += c.Credits
			case "论文通过后":
				thesis += c.Credits
			case "学期待核":
				warnings = append(warnings, c.Name+"（"+c.Code+"）仅在方案中显示选课，未计入本学期。")
			default:
				earned += c.Credits
				if official[c.Code] {
					base += c.Credits
				}
				if !ok {
					warnings = append(warnings, c.Name+" 的成绩与方案需核对。")
				}
			}
		}
		met := func(t tally) bool { return t.credits >= g.Required && t.count >= g.Count }
		end := tally{got.credits + now.credits, got.count + now.count}
		final := tally{end.credits + later.credits, end.count + later.count}
		var critical []string
		if met(end) && !met(got) {
			for _, c := range items {
				if c["state"] != "本学期" {
					continue
				}
				if !met(tally{end.credits - credits[str(c, "code")], end.count - 1}) {
					critical = append(critical, str(c, "name"))
				}
			}
		}
		for _, code := range slices.Sorted(maps.Keys(members)) {
			c, ok := passed[code]
			if !ok {
				continue
			}
			left := tally{end.credits - c.Credits, end.count - 1}
			transfers[c.Code] = append(transfers[c.Code], M{"name": g.Name, "remaining": left.credits, "count": left.count,
				"required": g.Required, "min_count": g.Count, "met": met(left)})
		}
		state := "缺口"
		switch {
		case reported.credits != g.Recorded || (g.Count > 0 && reported.count != g.Completed) || g.Met && !met(got):
			state = "数据待核"
			warnings = append(warnings, g.Name+" 的明细与课组合计不同，请以学校确认为准。")
		case g.Met && met(got):
			state = "已达标"
		case met(got):
			state = "待同步"
		case met(end):
			state = "本学期通过后达标"
		case met(final):
			state = "论文通过后达标"
		default:
			// Proposed equivalences are directional evidence only. Neither a
			// candidate nor a matching title changes credits or approved status.
			targets := map[string]bool{}
			for _, id := range in.Catalog[g.Name] {
				targets[id] = true
			}
			for _, rel := range in.Relations {
				from, ok := passed[rel.From]
				key := g.Name + "|" + rel.From + "|" + rel.To
				_, alreadyPassed := passed[rel.To]
				if !ok || ignore[key] || !targets[rel.To] || alreadyPassed || official[rel.To] || members[rel.From] || rel.Page < 1 || rel.Credits < 0 || !academicCode.MatchString(rel.To) {
					continue
				}
				ignore[key] = true
				alternatives = append(alternatives, M{"group": g.Name, "from": from.Code, "name": from.Name, "credits": from.Credits,
					"to": rel.To, "target": rel.Name, "target_credits": rel.Credits, "page": rel.Page, "in_plan": official[rel.From],
					"covers": met(tally{final.credits + rel.Credits, final.count + 1})})
				state = "替代待认定"
			}
		}
		groups = append(groups, M{"name": g.Name, "required": g.Required, "recorded": g.Recorded, "count": g.Count, "earned": got.credits, "completed": got.count,
			"end": end.credits, "end_count": end.count, "final": final.credits, "final_count": final.count, "status": state, "courses": items, "critical": critical})
	}
	if base != in.Recorded {
		warnings = append(warnings, fmt.Sprintf("课表明细去重为 %g 学分，方案页显示 %g，合计需复核。", base, in.Recorded))
	}
	for _, code := range slices.Sorted(maps.Keys(enrolled)) {
		if !seen[code] {
			warnings = append(warnings, code+" 未在个人方案明细中匹配，本次未计入。")
		}
	}
	for _, alt := range alternatives {
		alt["impacts"] = transfers[str(alt, "from")]
	}
	return M{"year": in.Year, "major": in.School + " · " + in.Major, "term": in.Term, "rule": in.Rule,
		"required": in.Required, "recorded": in.Recorded, "earned": earned, "end": earned + term, "final": earned + term + thesis, "thesis": thesis,
		"groups": groups, "courses": ledger, "alternatives": alternatives, "warnings": warnings, "sources": in.sources(), "excerpts": in.Excerpts}
}
