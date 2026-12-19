import test from 'node:test';
import assert from 'node:assert/strict';
import { makeReport, csvCell } from '../src/lib/benchmark.js';

test('scores compare upload, download and latency and skip invalid samples', () => {
  const best = {rtt:10,upload:100,download:100};
  const slow = {rtt:20,upload:50,download:50};
  const list = [slow,best,{error:'busy'}, {...slow,upload:Infinity}, {...slow,download:0}];
  const result = makeReport(list);
  assert.deepEqual(result.ranked.map(r => r.score),[100,50]);
  assert.equal(result.failed.length,3);
  assert.equal(result.ping,best);
  assert.equal(result.up,best);
  assert.equal(result.down,best);
  assert.deepEqual(makeReport([]), {ranked:[],failed:[]});
});

test('export preserves commas, quotes and formula-like labels', () => {
  assert.equal(csvCell('a,"b"'), '"a,""b"""');
  assert.equal(csvCell(' +test'), '"\' +test"');
  assert.equal(csvCell(0), '"0"');
});

test('loaded RTT can outweigh a small advantage in idle RTT', () => {
  const clean={rtt:20,upload:100,download:100,jitter_ms:1,up_p95_ms:25,down_p95_ms:30};
  const busy={...clean,rtt:19,up_p95_ms:300,down_p95_ms:400};
  const {ranked}=makeReport([busy,clean]);
  assert.equal(ranked[0].rtt,20);
  assert.ok(ranked[0].score>ranked[1].score);
});
