package s3

import "encoding/xml"

type lifecycle struct {
	XMLName xml.Name  `xml:"LifecycleConfiguration"`
	NS      string    `xml:"xmlns,attr,omitempty"`
	Rules   []ruleXML `xml:"Rule"`
}

type days struct {
	Days int `xml:"Days"`
}

type transition struct {
	Days         int    `xml:"Days"`
	StorageClass string `xml:"StorageClass"`
}

type abort struct {
	Days int `xml:"DaysAfterInitiation"`
}

type filter struct {
	Prefix string `xml:"Prefix"`
}

type ruleXML struct {
	ID         string      `xml:"ID"`
	Filter     filter      `xml:"Filter"`
	Status     string      `xml:"Status"`
	Transition *transition `xml:"Transition,omitempty"`
	Expiration *days       `xml:"Expiration,omitempty"`
	Abort      *abort      `xml:"AbortIncompleteMultipartUpload,omitempty"`
}

func lifecycleOf(rules []Rule) lifecycle {
	out := lifecycle{NS: namespace}
	for _, rule := range rules {
		one := ruleXML{ID: rule.ID, Filter: filter{Prefix: rule.Prefix}, Status: statusOn}
		if rule.TransitionDays > 0 {
			one.Transition = &transition{Days: rule.TransitionDays, StorageClass: rule.StorageClass}
		}
		if rule.ExpireDays > 0 {
			one.Expiration = &days{Days: rule.ExpireDays}
		}
		if rule.AbortDays > 0 {
			one.Abort = &abort{Days: rule.AbortDays}
		}
		out.Rules = append(out.Rules, one)
	}
	return out
}

func rulesOf(read lifecycle) []Rule {
	rules := make([]Rule, 0, len(read.Rules))
	for _, one := range read.Rules {
		rule := Rule{ID: one.ID, Prefix: one.Filter.Prefix}
		if one.Transition != nil {
			rule.TransitionDays, rule.StorageClass = one.Transition.Days, one.Transition.StorageClass
		}
		if one.Expiration != nil {
			rule.ExpireDays = one.Expiration.Days
		}
		if one.Abort != nil {
			rule.AbortDays = one.Abort.Days
		}
		rules = append(rules, rule)
	}
	return rules
}
