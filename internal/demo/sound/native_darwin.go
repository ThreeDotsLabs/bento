//go:build darwin

package sound

//#cgo CFLAGS: -x objective-c -fobjc-arc
//#cgo LDFLAGS: -framework Foundation -framework AVFoundation -framework CoreAudio -framework AudioToolbox
//#import <Foundation/Foundation.h>
//#import <AVFoundation/AVFoundation.h>
//#import <CoreAudio/CoreAudio.h>
//#import <AudioToolbox/AudioToolbox.h>
//#include <stdint.h>
//#include <stdio.h>
//#include <stdlib.h>
//#include <string.h>
//typedef struct { double v, target, up, down; } bentoLevel;
//static void bentoLevelStep(bentoLevel *l, double dt) {
//	if (l->v < l->target) {
//		l->v = fmin(l->target, l->v + (l->up > 0 ? dt / l->up : 1));
//	} else if (l->v > l->target) {
//		l->v = fmax(l->target, l->v - (l->down > 0 ? dt / l->down : 1));
//	}
//}
//@interface BentoTrack : NSObject
//@property(strong) AVAudioPCMBuffer *pcm;
//@property int64_t loopEnd, bar, beat, ending, endFade;
//@property double gain;
//@end
//@implementation BentoTrack
//@end
//@interface BentoBed : NSObject
//@property(strong) AVAudioPlayerNode *node;
//@property(strong) BentoTrack *track;
//@property(copy) NSString *name;
//@property int64_t nextAt, nextBeat;
//@property int64_t cutAt;
//@property BOOL gated;
//@property BOOL ending, over, live;
//@end
//@implementation BentoBed {
//@public
//	bentoLevel gate;
//}
//@end
//@interface BentoSound : NSObject
//@property(strong) AVAudioEngine *engine;
//@property(strong) AVAudioMixerNode *beds;
//@property(strong) BentoBed *bed, *other;
//@property(strong) AVAudioPlayerNode *voice, *fx;
//@property(strong) NSMutableDictionary<NSString *, BentoTrack *> *tracks;
//@property(strong) NSMutableDictionary<NSString *, AVAudioPCMBuffer *> *clips;
//@property(strong) dispatch_queue_t q;
//@property(strong) dispatch_source_t timer;
//@property(strong) id changed;
//@property double rate;
//@property double latency;
//@property int64_t ioFrames;
//@property BOOL speaking, held, fading, done;
//@property BOOL ducked;
//@property double duckFrom, duckTo, duckStart, duckFor, duckDownFor, duckBackFor;
//@property uint64_t line;
//@property double dipUntil;
//@property double lastTick;
//@property double duckLevel;
//@property int64_t minAhead, dry;
//@end
//@implementation BentoSound {
//@public
//	bentoLevel duck, dip, hold, mute, fade, bedLevel, otherLevel, voiceLevel;
//}
//@end
//static double bentoNow(void) { return CFAbsoluteTimeGetCurrent(); }
//static int64_t bentoNodeNow(AVAudioPlayerNode *n) {
//	AVAudioTime *t = n.lastRenderTime;
//	if (t == nil) {
//		return -1;
//	}
//	AVAudioTime *p = [n playerTimeForNodeTime:t];
//	if (p == nil || !p.sampleTimeValid) {
//		return -1;
//	}
//	return p.sampleTime;
//}
//static AVAudioPCMBuffer *bentoSlice(AVAudioPCMBuffer *pcm, int64_t from, int64_t len) {
//	if (from >= pcm.frameLength) {
//		return nil;
//	}
//	if (from + len > pcm.frameLength) {
//		len = pcm.frameLength - from;
//	}
//	if (from == 0 && len == pcm.frameLength) {
//		return pcm;
//	}
//	AVAudioPCMBuffer *out = [[AVAudioPCMBuffer alloc] initWithPCMFormat:pcm.format frameCapacity:(AVAudioFrameCount)len];
//	out.frameLength = (AVAudioFrameCount)len;
//	for (AVAudioChannelCount c = 0; c < pcm.format.channelCount; c++) {
//		memcpy(out.floatChannelData[c], pcm.floatChannelData[c] + from, (size_t)len * sizeof(float));
//	}
//	return out;
//}
//static int64_t bentoCeil(int64_t v, int64_t step) {
//	int64_t r = v % step;
//	return r ? v + step - r : v;
//}
//static AVAudioPCMBuffer *bentoNextSegment(BentoBed *b) {
//	BentoTrack *t = b.track;
//	if (b.over) {
//		return nil;
//	}
//	int64_t perBar = t.beat > 0 ? t.bar / t.beat : 1;
//	if (b.ending && (t.beat <= 0 || b.nextBeat % perBar == 0)) {
//		b.over = YES;
//		return bentoSlice(t.pcm, t.ending, t.pcm.frameLength - t.ending);
//	}
//	int64_t loop = t.loopEnd > 0 ? t.loopEnd : t.pcm.frameLength;
//	if (t.beat <= 0) {
//		return bentoSlice(t.pcm, 0, loop);
//	}
//	int64_t beats = loop / t.beat;
//	AVAudioPCMBuffer *s = bentoSlice(t.pcm, b.nextBeat * t.beat, t.beat);
//	b.nextBeat = (b.nextBeat + 1) % (beats > 0 ? beats : 1);
//	return s;
//}
//static const double bentoLead = 2.0;
//static const double bentoGateFade = 0.015, bentoTickFor = 0.01;
//static void bentoGate(BentoSound *s, BentoBed *b, double dt) {
//	if (b.gated) {
//		int64_t now = bentoNodeNow(b.node);
//		if (now >= 0 && now + s.ioFrames + (int64_t)((bentoGateFade + bentoTickFor) * s.rate) >= b.cutAt) {
//			b->gate.target = 0;
//		}
//	}
//	bentoLevelStep(&b->gate, dt);
//}
//static void bentoSchedule(BentoSound *s, BentoBed *b, int64_t now, int64_t lead) {
//	while (b.nextAt - now < lead) {
//		AVAudioPCMBuffer *seg = bentoNextSegment(b);
//		if (seg == nil) {
//			return;
//		}
//		AVAudioTime *at = [AVAudioTime timeWithSampleTime:b.nextAt atRate:s.rate];
//		[b.node scheduleBuffer:seg atTime:at options:0 completionHandler:nil];
//		b.nextAt += seg.frameLength;
//	}
//}
//static void bentoFill(BentoSound *s, BentoBed *b) {
//	if (!b.live || b.gated) {
//		return;
//	}
//	int64_t now = bentoNodeNow(b.node);
//	if (now < 0) {
//		return;
//	}
//	if (!b.over && !b.ending) {
//		int64_t ahead = b.nextAt - now;
//		if (ahead < s.minAhead) {
//			s.minAhead = ahead;
//		}
//		if (ahead <= 0) {
//			s.dry++;
//		}
//	}
//	bentoSchedule(s, b, now, (int64_t)(bentoLead * s.rate));
//}
//static void bentoStartBed(BentoSound *s, BentoBed *b, NSString *name, BentoTrack *t, int64_t from) {
//	[b.node stop];
//	b.track = t;
//	b.name = name;
//	b.nextAt = 0;
//	b.nextBeat = 0;
//	b.cutAt = 0;
//	b.gated = NO;
//	b->gate = (bentoLevel){1, 1, 0, bentoGateFade};
//	b.ending = NO;
//	b.over = NO;
//	b.live = YES;
//	int64_t loop = t.loopEnd > 0 ? t.loopEnd : t.pcm.frameLength;
//	from = from > 0 && loop > 0 ? from % loop : 0;
//	AVAudioPCMBuffer *first = nil;
//	if (t.beat > 0) {
//		b.nextBeat = from / t.beat;
//		first = bentoNextSegment(b);
//	} else if (from > 0) {
//		first = bentoSlice(t.pcm, from, loop - from);
//	} else {
//		first = bentoNextSegment(b);
//	}
//	if (first != nil) {
//		[b.node scheduleBuffer:first atTime:nil options:0 completionHandler:nil];
//		b.nextAt = first.frameLength;
//	}
//	bentoSchedule(s, b, 0, (int64_t)(bentoLead * s.rate));
//	[b.node play];
//}
//static void bentoStopBed(BentoBed *b) {
//	b.live = NO;
//	b.name = nil;
//	[b.node stop];
//}
//static void bentoRelease(BentoSound *s) {
//	if (s.done) {
//		return;
//	}
//	s.done = YES;
//	if (s.timer != nil) {
//		dispatch_source_cancel(s.timer);
//		s.timer = nil;
//	}
//	if (s.changed != nil) {
//		[[NSNotificationCenter defaultCenter] removeObserver:s.changed];
//		s.changed = nil;
//	}
//	[s.engine stop];
//	s.tracks = nil;
//	s.clips = nil;
//}
//static void bentoDuckStep(BentoSound *s, double now) {
//	double to = s.ducked ? s.duckLevel : 1;
//	if (to != s.duckTo) {
//		s.duckFrom = s->duck.v;
//		s.duckTo = to;
//		s.duckStart = now;
//		double part = fabs(to - s.duckFrom) / (1 - s.duckLevel);
//		s.duckFor = (to < s.duckFrom ? s.duckDownFor : s.duckBackFor) * part;
//	}
//	double u = s.duckFor > 0 ? fmin(1, (now - s.duckStart) / s.duckFor) : 1;
//	s->duck.v = s.duckFrom + (s.duckTo - s.duckFrom) * u * u * (3 - 2 * u);
//}
//static void bentoTick(BentoSound *s) {
//	if (s.done) {
//		return;
//	}
//	double now = bentoNow();
//	double dt = s.lastTick > 0 ? fmin(now - s.lastTick, 0.1) : 0.01;
//	s.lastTick = now;
//	bentoDuckStep(s, now);
//	s->dip.target = now < s.dipUntil ? 0.8 : 1;
//	s->hold.target = s.held ? 0.30 : 1;
//	bentoLevel *ls[] = {&s->dip, &s->hold, &s->mute, &s->fade, &s->bedLevel, &s->otherLevel, &s->voiceLevel};
//	for (size_t i = 0; i < sizeof(ls) / sizeof(ls[0]); i++) {
//		bentoLevelStep(ls[i], dt);
//	}
//	s.beds.outputVolume = (float)(s->duck.v * s->dip.v * s->hold.v);
//	s.engine.mainMixerNode.outputVolume = (float)(s->mute.v * s->fade.v);
//	bentoGate(s, s.bed, dt);
//	bentoGate(s, s.other, dt);
//	s.bed.node.volume = (float)(s->bedLevel.v * s.bed->gate.v * s.bed.track.gain);
//	s.other.node.volume = (float)(s->otherLevel.v * s.other->gate.v * s.other.track.gain);
//	s.voice.volume = (float)s->voiceLevel.v;
//	if (s.other.live && (s->otherLevel.v <= 0 || s.other.gated && s.other->gate.v <= 0)) {
//		bentoStopBed(s.other);
//	}
//	if (s->voiceLevel.target <= 0 && s->voiceLevel.v <= 0) {
//		[s.voice stop];
//		s->voiceLevel.target = 1;
//		s->voiceLevel.v = 1;
//	}
//	bentoFill(s, s.bed);
//	bentoFill(s, s.other);
//	if (s.fading && s->fade.v <= 0) {
//		bentoRelease(s);
//		CFBridgingRelease((__bridge CFTypeRef)s);
//	}
//}
//static BOOL bentoProp(AudioObjectID o, AudioObjectPropertySelector sel, AudioObjectPropertyScope scope, void *out, UInt32 size) {
//	AudioObjectPropertyAddress a = {sel, scope, 0};
//	UInt32 n = size;
//	return AudioObjectGetPropertyData(o, &a, 0, NULL, &n, out) == noErr && n == size;
//}
//static void bentoLatencyOf(BentoSound *s) {
//	double sec = 0;
//	int64_t io = 0;
//	AudioUnit au = s.engine.outputNode.audioUnit;
//	AudioDeviceID dev = kAudioObjectUnknown;
//	UInt32 size = sizeof(dev);
//	if (au != NULL && AudioUnitGetProperty(au, kAudioOutputUnitProperty_CurrentDevice, kAudioUnitScope_Global, 0, &dev, &size) == noErr && dev != kAudioObjectUnknown) {
//		Float64 rate = 0;
//		UInt32 lat = 0, safety = 0, buf = 0, stream = 0;
//		bentoProp(dev, kAudioDevicePropertyNominalSampleRate, kAudioObjectPropertyScopeGlobal, &rate, sizeof(rate));
//		bentoProp(dev, kAudioDevicePropertyLatency, kAudioObjectPropertyScopeOutput, &lat, sizeof(lat));
//		bentoProp(dev, kAudioDevicePropertySafetyOffset, kAudioObjectPropertyScopeOutput, &safety, sizeof(safety));
//		bentoProp(dev, kAudioDevicePropertyBufferFrameSize, kAudioObjectPropertyScopeOutput, &buf, sizeof(buf));
//		AudioStreamID streams[8];
//		UInt32 n = sizeof(streams);
//		AudioObjectPropertyAddress a = {kAudioDevicePropertyStreams, kAudioObjectPropertyScopeOutput, 0};
//		if (AudioObjectGetPropertyData(dev, &a, 0, NULL, &n, streams) == noErr && n >= sizeof(AudioStreamID)) {
//			bentoProp(streams[0], kAudioStreamPropertyLatency, kAudioObjectPropertyScopeGlobal, &stream, sizeof(stream));
//		}
//		if (rate > 0) {
//			sec = (double)(lat + safety + buf + stream) / rate;
//			io = (int64_t)llround((double)buf * s.rate / rate);
//		}
//	}
//	if (sec <= 0) {
//		sec = s.engine.outputNode.presentationLatency;
//	}
//	s.latency = sec;
//	s.ioFrames = io;
//}
//static BentoSound *bentoOf(uintptr_t h) { return (__bridge BentoSound *)(void *)h; }
//static AVAudioPCMBuffer *bentoRead(NSString *path, NSString **why) {
//	NSError *e = nil;
//	AVAudioFile *f = [[AVAudioFile alloc] initForReading:[NSURL fileURLWithPath:path] error:&e];
//	if (f == nil) {
//		*why = [NSString stringWithFormat:@"%@: %@", path.lastPathComponent, e.localizedDescription];
//		return nil;
//	}
//	AVAudioPCMBuffer *b = [[AVAudioPCMBuffer alloc] initWithPCMFormat:f.processingFormat frameCapacity:(AVAudioFrameCount)f.length];
//	if (![f readIntoBuffer:b error:&e]) {
//		*why = [NSString stringWithFormat:@"%@: %@", path.lastPathComponent, e.localizedDescription];
//		return nil;
//	}
//	return b;
//}
//static uintptr_t bentoOpen(const char *tracks, const char *clips, double duckLevel, double attack, double release, char **err) {
//	@autoreleasepool {
//		BentoSound *s = [BentoSound new];
//		s.tracks = [NSMutableDictionary new];
//		s.clips = [NSMutableDictionary new];
//		NSString *why = nil;
//		AVAudioFormat *bedFormat = nil, *voiceFormat = nil, *fxFormat = nil;
//		for (NSString *row in [[NSString stringWithUTF8String:tracks] componentsSeparatedByString:@"\n"]) {
//			NSArray<NSString *> *f = [row componentsSeparatedByString:@"\t"];
//			if (f.count != 8) {
//				continue;
//			}
//			AVAudioPCMBuffer *pcm = bentoRead(f[1], &why);
//			if (pcm == nil) {
//				*err = strdup(why.UTF8String);
//				return 0;
//			}
//			if (bedFormat == nil) {
//				bedFormat = pcm.format;
//			} else if (![pcm.format isEqual:bedFormat]) {
//				*err = strdup([NSString stringWithFormat:@"%@ is not in the other track's format", f[0]].UTF8String);
//				return 0;
//			}
//			double sr = pcm.format.sampleRate;
//			BentoTrack *t = [BentoTrack new];
//			t.pcm = pcm;
//			t.loopEnd = (int64_t)llround(f[2].doubleValue * sr);
//			t.bar = (int64_t)llround(f[3].doubleValue * sr);
//			t.beat = (int64_t)llround(f[4].doubleValue * sr);
//			t.ending = (int64_t)llround(f[5].doubleValue * sr);
//			t.endFade = (int64_t)llround(f[6].doubleValue * sr);
//			t.gain = f[7].doubleValue;
//			s.tracks[f[0]] = t;
//		}
//		for (NSString *row in [[NSString stringWithUTF8String:clips] componentsSeparatedByString:@"\n"]) {
//			NSArray<NSString *> *f = [row componentsSeparatedByString:@"\t"];
//			if (f.count != 4) {
//				continue;
//			}
//			AVAudioPCMBuffer *pcm = bentoRead(f[1], &why);
//			if (pcm == nil) {
//				*err = strdup(why.UTF8String);
//				return 0;
//			}
//			AVAudioFormat *__strong *want = [f[2] isEqualToString:@"voice"] ? &voiceFormat : &fxFormat;
//			if (*want == nil) {
//				*want = pcm.format;
//			} else if (![pcm.format isEqual:*want]) {
//				*err = strdup([NSString stringWithFormat:@"%@ is not in the format of the others", f[0]].UTF8String);
//				return 0;
//			}
//			float gain = (float)f[3].doubleValue;
//			if (gain != 1) {
//				for (AVAudioChannelCount c = 0; c < pcm.format.channelCount; c++) {
//					float *d = pcm.floatChannelData[c];
//					for (AVAudioFrameCount i = 0; i < pcm.frameLength; i++) {
//						d[i] *= gain;
//					}
//				}
//			}
//			s.clips[f[0]] = pcm;
//		}
//		if (bedFormat == nil || voiceFormat == nil || fxFormat == nil) {
//			*err = strdup("a track, a line or a one-shot is missing");
//			return 0;
//		}
//		s.rate = bedFormat.sampleRate;
//		s.engine = [AVAudioEngine new];
//		s.beds = [AVAudioMixerNode new];
//		s.bed = [BentoBed new];
//		s.other = [BentoBed new];
//		s.bed.node = [AVAudioPlayerNode new];
//		s.other.node = [AVAudioPlayerNode new];
//		s.voice = [AVAudioPlayerNode new];
//		s.fx = [AVAudioPlayerNode new];
//		for (AVAudioNode *n in @[s.beds, s.bed.node, s.other.node, s.voice, s.fx]) {
//			[s.engine attachNode:n];
//		}
//		[s.engine connect:s.bed.node to:s.beds format:bedFormat];
//		[s.engine connect:s.other.node to:s.beds format:bedFormat];
//		[s.engine connect:s.beds to:s.engine.mainMixerNode format:bedFormat];
//		[s.engine connect:s.voice to:s.engine.mainMixerNode format:voiceFormat];
//		[s.engine connect:s.fx to:s.engine.mainMixerNode format:fxFormat];
//		s.duckLevel = duckLevel;
//		s->duck = (bentoLevel){1, 1, 0, 0};
//		s.duckFrom = 1;
//		s.duckTo = 1;
//		s.duckDownFor = attack;
//		s.duckBackFor = release;
//		s.minAhead = INT64_MAX;
//		s->dip = (bentoLevel){1, 1, 0.3 / 0.2, 0.05 / 0.2};
//		s->hold = (bentoLevel){1, 1, 0.2 / 0.7, 0.2 / 0.7};
//		s->mute = (bentoLevel){1, 1, 0.15, 0.15};
//		s->fade = (bentoLevel){1, 1, 0, 1.2};
//		s->bedLevel = (bentoLevel){1, 1, 0, 0.3};
//		s->otherLevel = (bentoLevel){0, 0, 0, 0.3};
//		s->voiceLevel = (bentoLevel){1, 1, 0, 0.1};
//		NSError *e = nil;
//		[s.engine prepare];
//		if (![s.engine startAndReturnError:&e]) {
//			*err = strdup(e ? e.localizedDescription.UTF8String : "the audio engine would not start");
//			return 0;
//		}
//		bentoLatencyOf(s);
//		s.q = dispatch_queue_create("bento.demo.sound", dispatch_queue_attr_make_with_qos_class(DISPATCH_QUEUE_SERIAL, QOS_CLASS_USER_INTERACTIVE, 0));
//		__weak BentoSound *weak = s;
//		s.changed = [[NSNotificationCenter defaultCenter] addObserverForName:AVAudioEngineConfigurationChangeNotification object:s.engine queue:nil usingBlock:^(NSNotification *n) {
//			BentoSound *ss = weak;
//			if (ss == nil) {
//				return;
//			}
//			dispatch_async(ss.q, ^{
//				if (ss.done) {
//					return;
//				}
//				NSError *e2 = nil;
//				BOOL started = [ss.engine startAndReturnError:&e2];
//				bentoLatencyOf(ss);
//				if (started && ss.bed.live && !ss.bed.over) {
//					bentoStartBed(ss, ss.bed, ss.bed.name, ss.bed.track, 0);
//				}
//			});
//		}];
//		s.timer = dispatch_source_create(DISPATCH_SOURCE_TYPE_TIMER, 0, 0, s.q);
//		dispatch_source_set_timer(s.timer, dispatch_time(DISPATCH_TIME_NOW, 0), 10 * NSEC_PER_MSEC, 2 * NSEC_PER_MSEC);
//		dispatch_source_set_event_handler(s.timer, ^{
//			BentoSound *ss = weak;
//			if (ss != nil) {
//				bentoTick(ss);
//			}
//		});
//		dispatch_resume(s.timer);
//		return (uintptr_t)CFBridgingRetain(s);
//	}
//}
//static void bentoBed(uintptr_t h, const char *name, double from) {
//	BentoSound *s = bentoOf(h);
//	NSString *n = [NSString stringWithUTF8String:name];
//	dispatch_async(s.q, ^{
//		BentoTrack *t = s.tracks[n];
//		if (s.done || t == nil) {
//			return;
//		}
//		if (s.bed.live) {
//			BentoBed *was = s.bed;
//			s.bed = s.other;
//			s.other = was;
//			s->otherLevel = s->bedLevel;
//			s->otherLevel.target = 0;
//		}
//		s->bedLevel.v = 1;
//		s->bedLevel.target = 1;
//		bentoStartBed(s, s.bed, n, t, (int64_t)llround(from * s.rate));
//	});
//}
//static void bentoEndOnBar(BentoSound *s, BentoBed *b, double margin) {
//	BentoTrack *t = b.track;
//	AVAudioTime *r = b.node.lastRenderTime;
//	AVAudioTime *p = r != nil ? [b.node playerTimeForNodeTime:r] : nil;
//	if (r == nil || !r.hostTimeValid || p == nil || !p.sampleTimeValid) {
//		b.ending = YES;
//		return;
//	}
//	int64_t now = p.sampleTime;
//	int64_t at = bentoCeil(now + (int64_t)llround(margin * s.rate), t.bar);
//	if (at >= b.nextAt) {
//		b.ending = YES;
//		return;
//	}
//	uint64_t host = r.hostTime + [AVAudioTime hostTimeForSeconds:(double)(at - now) / s.rate];
//	BentoBed *was = s.bed;
//	if (s.other.live) {
//		bentoStopBed(s.other);
//	}
//	s.bed = s.other;
//	s.other = was;
//	s->otherLevel = s->bedLevel;
//	was.cutAt = at;
//	was.gated = YES;
//	BentoBed *e = s.bed;
//	[e.node stop];
//	e.track = t;
//	e.name = was.name;
//	e.live = YES;
//	e.over = YES;
//	e.ending = NO;
//	e.gated = NO;
//	e.cutAt = 0;
//	e->gate = (bentoLevel){1, 1, 0, bentoGateFade};
//	AVAudioPCMBuffer *end = bentoSlice(t.pcm, t.ending, t.pcm.frameLength - t.ending);
//	if (end != nil) {
//		[e.node scheduleBuffer:end atTime:nil options:0 completionHandler:nil];
//	}
//	s->bedLevel = (bentoLevel){1, 1, 0, 0.3};
//	e.node.volume = (float)t.gain;
//	[e.node playAtTime:[AVAudioTime timeWithHostTime:host]];
//}
//static void bentoEndBed(uintptr_t h, double margin) {
//	BentoSound *s = bentoOf(h);
//	dispatch_async(s.q, ^{
//		BentoBed *b = s.bed;
//		if (s.done || !b.live || b.ending || b.over) {
//			return;
//		}
//		BentoTrack *t = b.track;
//		if (t.bar > 0) {
//			bentoEndOnBar(s, b, margin);
//			return;
//		}
//		BentoBed *was = s.bed;
//		s.bed = s.other;
//		s.other = was;
//		s->otherLevel = s->bedLevel;
//		s->otherLevel.down = (double)t.endFade / s.rate;
//		s->otherLevel.target = 0;
//		[s.bed.node stop];
//		s.bed.track = t;
//		s.bed.name = was.name;
//		s.bed.live = YES;
//		s.bed.over = YES;
//		s.bed.ending = NO;
//		AVAudioPCMBuffer *end = bentoSlice(t.pcm, t.ending, t.pcm.frameLength - t.ending);
//		if (end != nil) {
//			[s.bed.node scheduleBuffer:end atTime:nil options:0 completionHandler:nil];
//		}
//		s->bedLevel = (bentoLevel){0, 1, (double)t.endFade / s.rate, 0.3};
//		s.bed.node.volume = 0;
//		[s.bed.node play];
//	});
//}
//static void bentoPlay(uintptr_t h, const char *name, double dip, double dipFor) {
//	BentoSound *s = bentoOf(h);
//	NSString *n = [NSString stringWithUTF8String:name];
//	dispatch_async(s.q, ^{
//		if (s.done) {
//			return;
//		}
//		AVAudioPCMBuffer *pcm = s.clips[n];
//		if (pcm == nil) {
//			return;
//		}
//		s.fx.volume = 1;
//		[s.fx scheduleBuffer:pcm atTime:nil options:AVAudioPlayerNodeBufferInterrupts completionHandler:nil];
//		[s.fx play];
//		if (dip > 0) {
//			s.dipUntil = bentoNow() + dipFor;
//		}
//	});
//}
//static void bentoSay(uintptr_t h, const char *name) {
//	BentoSound *s = bentoOf(h);
//	NSString *n = [NSString stringWithUTF8String:name];
//	dispatch_async(s.q, ^{
//		AVAudioPCMBuffer *pcm = s.clips[n];
//		if (s.done || pcm == nil) {
//			return;
//		}
//		s.line++;
//		uint64_t line = s.line;
//		[s.voice stop];
//		s->voiceLevel = (bentoLevel){1, 1, 0, 0.1};
//		s.voice.volume = 1;
//		s.speaking = YES;
//		__weak BentoSound *weak = s;
//		[s.voice scheduleBuffer:pcm atTime:nil options:0 completionCallbackType:AVAudioPlayerNodeCompletionDataPlayedBack completionHandler:^(AVAudioPlayerNodeCompletionCallbackType type) {
//			BentoSound *ss = weak;
//			if (ss == nil) {
//				return;
//			}
//			dispatch_async(ss.q, ^{
//				if (ss.line == line) {
//					ss.speaking = NO;
//				}
//			});
//		}];
//		[s.voice play];
//		if (s.held) {
//			[s.voice pause];
//		}
//	});
//}
//static void bentoHold(uintptr_t h, int on) {
//	BentoSound *s = bentoOf(h);
//	dispatch_async(s.q, ^{
//		if (s.done || s.held == (on != 0)) {
//			return;
//		}
//		s.held = on != 0;
//		if (s.held) {
//			[s.voice pause];
//		} else if (s.speaking) {
//			[s.voice play];
//		}
//	});
//}
//static void bentoMute(uintptr_t h, int on) {
//	BentoSound *s = bentoOf(h);
//	dispatch_async(s.q, ^{
//		s->mute.target = on ? 0 : 1;
//	});
//}
//static void bentoDuck(uintptr_t h, int on) {
//	BentoSound *s = bentoOf(h);
//	dispatch_async(s.q, ^{
//		s.ducked = on != 0;
//	});
//}
//static void bentoHush(uintptr_t h) {
//	BentoSound *s = bentoOf(h);
//	dispatch_async(s.q, ^{
//		s.line++;
//		s.speaking = NO;
//		s->voiceLevel.target = 0;
//	});
//}
//static void bentoFade(uintptr_t h) {
//	BentoSound *s = bentoOf(h);
//	dispatch_async(s.q, ^{
//		if (s.done || s.fading) {
//			return;
//		}
//		s.fading = YES;
//		s->fade.target = 0;
//	});
//}
//static void bentoStop(uintptr_t h) {
//	BentoSound *s = bentoOf(h);
//	dispatch_async(s.q, ^{
//		if (s.done) {
//			return;
//		}
//		BOOL fading = s.fading;
//		bentoRelease(s);
//		if (!fading) {
//			CFBridgingRelease((__bridge CFTypeRef)s);
//		}
//	});
//}
//static double bentoLatency(uintptr_t h) {
//	BentoSound *s = bentoOf(h);
//	__block double l = 0;
//	dispatch_sync(s.q, ^{
//		if (!s.done) {
//			bentoLatencyOf(s);
//			l = s.latency;
//		}
//	});
//	return l;
//}
//typedef struct {
//	char bed[64];
//	int ending, speaking, otherGated, otherLive;
//	double beds, main, volume, latency;
//	int64_t bedNow, nextAt, cutAt, ioFrames, minAhead, dry;
//} bentoStateOut;
//static void bentoState(uintptr_t h, bentoStateOut *out) {
//	BentoSound *s = bentoOf(h);
//	dispatch_sync(s.q, ^{
//		snprintf(out->bed, sizeof(out->bed), "%s", s.bed.live && s.bed.name ? s.bed.name.UTF8String : "");
//		out->ending = s.bed.ending || s.bed.over;
//		out->speaking = s.speaking;
//		out->otherGated = s.other.gated;
//		out->otherLive = s.other.live;
//		out->beds = s.beds.outputVolume;
//		out->main = s.engine.mainMixerNode.outputVolume;
//		out->volume = s.bed.node.volume;
//		out->latency = s.latency;
//		out->bedNow = bentoNodeNow(s.bed.node);
//		out->nextAt = s.bed.nextAt;
//		out->cutAt = s.other.cutAt;
//		out->ioFrames = s.ioFrames;
//		out->minAhead = s.minAhead;
//		out->dry = s.dry;
//	});
//}
import "C"

import (
	"fmt"
	"log"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Native struct {
	calls   chan func(h C.uintptr_t)
	once    sync.Once
	mu      sync.Mutex
	h       C.uintptr_t
	closed  bool
	ready   chan struct{}
	logf    func(format string, args ...any)
	latency atomic.Int64
}

const latencyEvery = 500 * time.Millisecond

const nativeQueue = 256

func NewNative(fsys files.FS, logf func(format string, args ...any)) *Native {
	if logf == nil {
		logf = log.Printf
	}
	n := &Native{calls: make(chan func(C.uintptr_t), nativeQueue), ready: make(chan struct{}), logf: logf}
	crash.Go("the demo's sound", func() { n.run(fsys) })
	return n
}

func (n *Native) run(fsys files.FS) {
	h, err := open(fsys)
	n.mu.Lock()
	n.h = h
	n.mu.Unlock()
	close(n.ready)
	if err != nil {
		n.logf("demo sound: off, it couldn't start: %v", err)
	}
	n.readLatency(h)
	tick := time.NewTicker(latencyEvery)
	defer tick.Stop()
	for {
		select {
		case call, ok := <-n.calls:
			if !ok {
				return
			}
			if h != 0 {
				call(h)
			}
		case <-tick.C:
			n.readLatency(h)
		}
	}
}

func (n *Native) readLatency(h C.uintptr_t) {
	n.mu.Lock()
	closed := n.closed
	n.mu.Unlock()
	if h == 0 || closed {
		return
	}
	n.latency.Store(int64(float64(C.bentoLatency(h)) * float64(time.Second)))
}

func (n *Native) OutputLatency() time.Duration { return time.Duration(n.latency.Load()) }

func open(fsys files.FS) (C.uintptr_t, error) {
	dir, err := fsys.MkdirTemp("", "bento-demo-sound-")
	if err != nil {
		return 0, err
	}
	write := func(file string) (string, error) {
		b, err := Asset(file)
		if err != nil {
			return "", err
		}
		path := filepath.Join(dir, file)
		return path, fsys.WriteFile(path, b, 0o644)
	}
	var tracks, clips strings.Builder
	for _, t := range Tracks {
		path, err := write(t.File)
		if err != nil {
			return 0, err
		}
		fmt.Fprintf(&tracks, "%s\t%s\t%.9f\t%.9f\t%.9f\t%.9f\t%.9f\t%.9f\n", t.Name, path, t.LoopEnd.Seconds(), t.Bar.Seconds(), t.Beat.Seconds(), t.Ending.Seconds(), t.EndFade.Seconds(), t.Gain())
	}
	for _, e := range Effects {
		if e.File == "" {
			continue
		}
		path, err := write(e.File)
		if err != nil {
			return 0, err
		}
		fmt.Fprintf(&clips, "%s\t%s\tfx\t%g\n", e.Name, path, e.Gain)
	}
	if err := LinesError(); err != nil {
		return 0, err
	}
	for _, l := range Lines() {
		path, err := write(l.File)
		if err != nil {
			return 0, err
		}
		fmt.Fprintf(&clips, "%s\t%s\tvoice\t1\n", l.Name, path)
	}
	ct, cc := C.CString(tracks.String()), C.CString(clips.String())
	defer C.free(unsafe.Pointer(ct))
	defer C.free(unsafe.Pointer(cc))
	var cerr *C.char
	h := C.bentoOpen(ct, cc, C.double(DuckLevel), C.double(DuckDown.Seconds()), C.double(DuckBack.Seconds()), &cerr)
	_ = fsys.RemoveAll(dir)
	if h == 0 {
		msg := "the audio engine would not start"
		if cerr != nil {
			msg = C.GoString(cerr)
			C.free(unsafe.Pointer(cerr))
		}
		return 0, fmt.Errorf("%s", msg)
	}
	return h, nil
}

func (n *Native) do(call func(C.uintptr_t)) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.hand(call)
}

func (n *Native) hand(call func(C.uintptr_t)) {
	if n.closed {
		return
	}
	select {
	case n.calls <- call:
	default:
		n.once.Do(func() { n.logf("demo sound: more calls than it could take; one went unplayed") })
	}
}

func (n *Native) last(call func(C.uintptr_t)) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !n.closed {
		n.hand(call)
		n.closed = true
		close(n.calls)
	}
}

func (n *Native) Bed(track string) {
	n.do(func(h C.uintptr_t) {
		c := C.CString(track)
		defer C.free(unsafe.Pointer(c))
		C.bentoBed(h, c, 0)
	})
}

func (n *Native) BedFrom(track string, from time.Duration) {
	n.do(func(h C.uintptr_t) {
		c := C.CString(track)
		defer C.free(unsafe.Pointer(c))
		C.bentoBed(h, c, C.double(from.Seconds()))
	})
}

func (n *Native) EndBed() {
	n.do(func(h C.uintptr_t) { C.bentoEndBed(h, C.double(EndMargin.Seconds())) })
}

func (n *Native) Play(effect string) {
	e, ok := EffectOf(effect)
	if !ok {
		return
	}
	n.do(func(h C.uintptr_t) {
		c := C.CString(effect)
		defer C.free(unsafe.Pointer(c))
		C.bentoPlay(h, c, C.double(e.Dip), C.double(e.DipFor.Seconds()))
	})
}

func (n *Native) Say(line string, _ ...OnWord) {
	n.do(func(h C.uintptr_t) {
		c := C.CString(line)
		defer C.free(unsafe.Pointer(c))
		C.bentoSay(h, c)
	})
}

func (n *Native) Hold(on bool) { n.do(func(h C.uintptr_t) { C.bentoHold(h, cbool(on)) }) }
func (n *Native) Mute(on bool) { n.do(func(h C.uintptr_t) { C.bentoMute(h, cbool(on)) }) }
func (n *Native) Hush()        { n.do(func(h C.uintptr_t) { C.bentoHush(h) }) }
func (n *Native) Duck(on bool) { n.do(func(h C.uintptr_t) { C.bentoDuck(h, cbool(on)) }) }
func (n *Native) Fade() {
	n.last(func(h C.uintptr_t) {
		n.sayQueue(h)
		C.bentoFade(h)
	})
}

func (n *Native) Stop() {
	n.last(func(h C.uintptr_t) {
		n.sayQueue(h)
		C.bentoStop(h)
	})
}

func (n *Native) sayQueue(h C.uintptr_t) {
	st := n.stateOf(h)
	if st.minAhead == math.MaxInt64 {
		return
	}
	n.logf("demo sound: the music was at least %.2f s scheduled ahead of what played; it ran dry %d times", float64(st.minAhead)/44100, st.dry)
}

func cbool(on bool) C.int {
	if on {
		return 1
	}
	return 0
}

type nativeState struct {
	bed                                   string
	ending, speaking, otherGated, otherOn bool
	beds, main, volume                    float64
	latency                               time.Duration
	bedNow, nextAt, cutAt, ioFrames       int64
	minAhead, dry                         int64
}

func (n *Native) state(within time.Duration) (nativeState, bool) {
	select {
	case <-n.ready:
	case <-time.After(within):
		return nativeState{}, false
	}
	n.mu.Lock()
	h := n.h
	n.mu.Unlock()
	if h == 0 {
		return nativeState{}, false
	}
	return n.stateOf(h), true
}

func (n *Native) stateOf(h C.uintptr_t) nativeState {
	var out C.bentoStateOut
	C.bentoState(h, &out)
	return nativeState{
		bed: C.GoString(&out.bed[0]), ending: out.ending != 0, speaking: out.speaking != 0,
		otherGated: out.otherGated != 0, otherOn: out.otherLive != 0,
		beds: float64(out.beds), main: float64(out.main), volume: float64(out.volume),
		latency: time.Duration(float64(out.latency) * float64(time.Second)),
		bedNow:  int64(out.bedNow), nextAt: int64(out.nextAt), cutAt: int64(out.cutAt), ioFrames: int64(out.ioFrames),
		minAhead: int64(out.minAhead), dry: int64(out.dry),
	}
}
