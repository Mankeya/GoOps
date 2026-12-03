package metrics

// Value returns the current value of the series name{labels} (counter or
// gauge value, histogram sample count) and whether it exists. Labels not
// given are not compared. It gathers the whole registry, so it is meant for
// tests and diagnostics, not hot paths.
func (r *Registry) Value(name string, labels map[string]string) (float64, bool) {
	families, err := r.reg.Gather()
	if err != nil {
		return 0, false
	}
	for _, f := range families {
		if f.GetName() != name {
			continue
		}
	next:
		for _, m := range f.GetMetric() {
			have := make(map[string]string, len(m.GetLabel()))
			for _, l := range m.GetLabel() {
				have[l.GetName()] = l.GetValue()
			}
			for k, v := range labels {
				if have[k] != v {
					continue next
				}
			}
			switch {
			case m.GetCounter() != nil:
				return m.GetCounter().GetValue(), true
			case m.GetGauge() != nil:
				return m.GetGauge().GetValue(), true
			case m.GetHistogram() != nil:
				return float64(m.GetHistogram().GetSampleCount()), true
			}
		}
	}
	return 0, false
}
