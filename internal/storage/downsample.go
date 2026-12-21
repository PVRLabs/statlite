package storage

// This file aggregates series points into fixed time buckets for dashboard charts.

import "time"

// AggregateSeries groups points into buckets of bucketDuration aligned to stable
// UTC clock boundaries (time.Truncate) so bucket edges stay fixed across refreshes.
// The first partial bucket uses series.Start so its timestamp never precedes the
// requested range.
//
// Counter-like fields are summed; gauges are averaged. Latency is weighted by
// the matching positive request delta for each point. Null metrics stay null.
// Empty buckets are not synthesized. Bucket identities are retained only when
// every contributing sample has the same value.
//
// If no two consecutive points share a bucket, the
// original series is returned unchanged (native resolution). Aggregation
// assumes points already contain restart-aware counter deltas.
func AggregateSeries(series *Series, bucketDuration time.Duration) *Series {
	if series == nil || bucketDuration <= 0 || len(series.Points) < 2 {
		return series
	}

	bucketStart := func(timestamp time.Time) time.Time {
		start := clockBucketStart(timestamp, bucketDuration)
		if start.Before(series.Start) {
			return series.Start.UTC()
		}
		return start
	}

	first := bucketStart(series.Points[0].Timestamp)
	previous := first
	i := 1
	for ; i < len(series.Points); i++ {
		current := bucketStart(series.Points[i].Timestamp)
		if current.Equal(previous) {
			break
		}
		previous = current
	}
	if i == len(series.Points) {
		return series
	}

	out := *series
	out.BucketMS = bucketDuration.Milliseconds()
	// Include space for the partial first bucket and the final bucket.
	span := series.Points[len(series.Points)-1].Timestamp.Sub(first)
	capacity := len(series.Points)
	if buckets := span / bucketDuration; buckets >= 0 && buckets < time.Duration(capacity-1) {
		capacity = int(buckets) + 2
	}
	out.Points = make([]SeriesPoint, 0, capacity)
	acc := newBucketAccumulator(first)
	acc.add(series.Points[0])
	for _, point := range series.Points[1:] {
		start := bucketStart(point.Timestamp)
		if !acc.start.Equal(start) {
			out.Points = append(out.Points, acc.point())
			acc = newBucketAccumulator(start)
		}
		acc.add(point)
	}
	out.Points = append(out.Points, acc.point())
	return &out
}

// clockBucketStart returns the UTC start of the bucket containing timestamp,
// aligned to absolute clock multiples of bucketDur (minute, 5m, 30m, 2h, …).
func clockBucketStart(timestamp time.Time, bucketDur time.Duration) time.Time {
	if bucketDur <= 0 {
		return timestamp.UTC()
	}
	return timestamp.UTC().Truncate(bucketDur)
}

type bucketAccumulator struct {
	start time.Time
	// Identity is retained only while every sample in this bucket agrees.
	identitySet  bool
	pollIDCommon bool
	appRunCommon bool
	pollID       int64
	appRunID     *int64

	requestsExtended, errorsExtended, latencyExtended bool
	requestsSum, http404Sum, http4xxSum, http5xxSum   float64
	requestsN, http404N, http4xxN, http5xxN           int

	latencyWeightedSum, latencyRequestsSum                    float64
	heapSum, cpuSum, hostCPUSum                               float64
	heapN, cpuN, hostCPUN                                     int
	hostMemoryUsedSum, hostMemoryTotalSum, hostMemoryUsageSum float64
	hostMemoryUsedN, hostMemoryTotalN, hostMemoryUsageN       int
	hostDiskUsedSum, hostDiskTotalSum, hostDiskUsageSum       float64
	hostDiskUsedN, hostDiskTotalN, hostDiskUsageN             int
}

func newBucketAccumulator(start time.Time) *bucketAccumulator {
	return &bucketAccumulator{start: start}
}

func (a *bucketAccumulator) add(point SeriesPoint) {
	if !a.identitySet {
		a.identitySet = true
		a.pollIDCommon = true
		a.appRunCommon = true
		a.pollID = point.PollID
		a.appRunID = point.AppRunID
	} else {
		if a.pollIDCommon && a.pollID != point.PollID {
			a.pollIDCommon = false
		}
		if a.appRunCommon && !sameAppRun(a.appRunID, point.AppRunID) {
			a.appRunCommon = false
		}
	}

	// Gaps contained within the bucket still contribute a complete delta.
	if point.RequestsExtended || point.ErrorsExtended {
		elapsed := point.Timestamp.Sub(a.start)
		if point.RequestsExtended && time.Duration(point.requestsSpan)*time.Millisecond > elapsed {
			a.requestsExtended = true
			a.latencyExtended = a.latencyExtended || point.LatencyExtended
		}
		if point.ErrorsExtended && time.Duration(point.errorsSpan)*time.Millisecond > elapsed {
			a.errorsExtended = true
		}
	}
	addSum(&a.requestsSum, &a.requestsN, point.Requests)
	addSum(&a.http404Sum, &a.http404N, point.HTTP404)
	addSum(&a.http4xxSum, &a.http4xxN, point.HTTP4xx)
	addSum(&a.http5xxSum, &a.http5xxN, point.HTTP5xx)
	addWeightedLatency(&a.latencyWeightedSum, &a.latencyRequestsSum, point.AverageLatencySeconds, point.Requests)
	addSum(&a.heapSum, &a.heapN, point.HeapUsedBytes)
	addSum(&a.cpuSum, &a.cpuN, point.ProcessCPUUsage)
	addSum(&a.hostCPUSum, &a.hostCPUN, point.HostCPUUsage)
	addSum(&a.hostMemoryUsedSum, &a.hostMemoryUsedN, point.HostMemoryUsedBytes)
	addSum(&a.hostMemoryTotalSum, &a.hostMemoryTotalN, point.HostMemoryTotalBytes)
	addSum(&a.hostMemoryUsageSum, &a.hostMemoryUsageN, point.HostMemoryUsage)
	addSum(&a.hostDiskUsedSum, &a.hostDiskUsedN, point.HostDiskUsedBytes)
	addSum(&a.hostDiskTotalSum, &a.hostDiskTotalN, point.HostDiskTotalBytes)
	addSum(&a.hostDiskUsageSum, &a.hostDiskUsageN, point.HostDiskUsage)
}

func (a *bucketAccumulator) point() SeriesPoint {
	point := SeriesPoint{
		Timestamp:             a.start,
		Requests:              sumResult(a.requestsSum, a.requestsN),
		RequestsExtended:      a.requestsExtended,
		HTTP404:               sumResult(a.http404Sum, a.http404N),
		HTTP4xx:               sumResult(a.http4xxSum, a.http4xxN),
		HTTP5xx:               sumResult(a.http5xxSum, a.http5xxN),
		ErrorsExtended:        a.errorsExtended,
		AverageLatencySeconds: weightedResult(a.latencyWeightedSum, a.latencyRequestsSum),
		LatencyExtended:       a.latencyExtended,
		HeapUsedBytes:         avgResult(a.heapSum, a.heapN),
		ProcessCPUUsage:       avgResult(a.cpuSum, a.cpuN),
		HostCPUUsage:          avgResult(a.hostCPUSum, a.hostCPUN),
		HostMemoryUsedBytes:   avgResult(a.hostMemoryUsedSum, a.hostMemoryUsedN),
		HostMemoryTotalBytes:  avgResult(a.hostMemoryTotalSum, a.hostMemoryTotalN),
		HostMemoryUsage:       avgResult(a.hostMemoryUsageSum, a.hostMemoryUsageN),
		HostDiskUsedBytes:     avgResult(a.hostDiskUsedSum, a.hostDiskUsedN),
		HostDiskTotalBytes:    avgResult(a.hostDiskTotalSum, a.hostDiskTotalN),
		HostDiskUsage:         avgResult(a.hostDiskUsageSum, a.hostDiskUsageN),
	}
	if a.pollIDCommon {
		point.PollID = a.pollID
	}
	if a.appRunCommon {
		point.AppRunID = a.appRunID
	}
	return point
}

func addSum(sum *float64, n *int, value *float64) {
	if value == nil {
		return
	}
	*sum += *value
	*n++
}

func addWeightedLatency(weightedSum, requestSum *float64, latency, requests *float64) {
	if latency == nil || requests == nil || *requests <= 0 {
		return
	}
	*weightedSum += *latency * *requests
	*requestSum += *requests
}

func sumResult(sum float64, n int) *float64 {
	if n == 0 {
		return nil
	}
	v := sum
	return &v
}

func avgResult(sum float64, n int) *float64 {
	if n == 0 {
		return nil
	}
	v := sum / float64(n)
	return &v
}

func weightedResult(weightedSum, weightSum float64) *float64 {
	if weightSum <= 0 {
		return nil
	}
	v := weightedSum / weightSum
	return &v
}
