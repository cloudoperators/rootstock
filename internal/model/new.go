package model

import "time"

func New(
	key string,
	labels map[string]string,
	value float64,
	valType MetricType,
	help string,
	timestamp *time.Time,
	meta *Metadata,
) *Metric {
	res := Metric{
		Key:    key,
		Value:  value,
		Type:   valType,
		Labels: labels,
		Help:   help,
	}
	if timestamp != nil {
		res.Timestamp = *timestamp
	} else {
		res.Timestamp = time.Now().In(time.UTC)
	}
	res.AddMeta(meta)
	return &res
}
