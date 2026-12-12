/* Bounded PCM WAV parsing and project audio asset helpers. */
(() => {
  'use strict';

  const MAX_FILE_BYTES = 8 * 1024 * 1024;
  const MAX_ASSETS = 32;
  const MAX_BASE64_BYTES = 16 * 1024 * 1024;
  const MAX_BASE64_CHARS = Math.ceil(MAX_FILE_BYTES / 3) * 4;

  function bytesFromBase64(value) {
    if (typeof value !== 'string' || !value || value.length > MAX_BASE64_CHARS || value.length % 4 !== 0 || !/^[A-Za-z0-9+/]*={0,2}$/.test(value))
      throw new Error('WAV 오디오 데이터의 base64 형식이 잘못되었습니다.');
    let binary;
    try { binary = atob(value); }
    catch { throw new Error('WAV 오디오 데이터의 base64 형식이 잘못되었습니다.'); }
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
    if (toBase64(bytes) !== value) throw new Error('WAV 오디오 데이터의 base64 형식이 잘못되었습니다.');
    return bytes;
  }

  function toBase64(bytes) {
    let binary = '';
    for (let offset = 0; offset < bytes.length; offset += 0x8000)
      binary += String.fromCharCode(...bytes.subarray(offset, Math.min(offset + 0x8000, bytes.length)));
    return btoa(binary);
  }

  function inspectWAV(input) {
    const bytes = input instanceof Uint8Array ? input : new Uint8Array(input);
    if (bytes.byteLength < 44 || bytes.byteLength > MAX_FILE_BYTES ||
        String.fromCharCode(...bytes.subarray(0, 4)) !== 'RIFF' ||
        String.fromCharCode(...bytes.subarray(8, 12)) !== 'WAVE')
      throw new Error('WAV 파일은 PCM RIFF/WAVE 형식이며 8 MiB 이하여야 합니다.');
    const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
    if (view.getUint32(4, true) + 8 !== bytes.byteLength)
      throw new Error('WAV 파일의 RIFF 크기가 실제 파일과 일치하지 않습니다.');

    let formatSeen = false, dataSeen = false;
    let channels = 0, bits = 0, sampleRate = 0, byteRate = 0, blockAlign = 0, dataBytes = 0;
    const tag = offset => String.fromCharCode(...bytes.subarray(offset, offset + 4));
    for (let offset = 12; offset < bytes.byteLength;) {
      if (bytes.byteLength - offset < 8) throw new Error('WAV 청크 헤더가 잘렸습니다.');
      const kind = tag(offset), size = view.getUint32(offset + 4, true), start = offset + 8, end = start + size;
      if (!Number.isSafeInteger(end) || end > bytes.byteLength) throw new Error('WAV 청크가 파일 범위를 벗어납니다.');
      if (kind === 'fmt ') {
        if (formatSeen || size < 16 || view.getUint16(start, true) !== 1)
          throw new Error('압축되지 않은 PCM WAV 형식 청크 하나가 필요합니다.');
        formatSeen = true;
        channels = view.getUint16(start + 2, true);
        sampleRate = view.getUint32(start + 4, true);
        byteRate = view.getUint32(start + 8, true);
        blockAlign = view.getUint16(start + 12, true);
        bits = view.getUint16(start + 14, true);
        if (size !== 16 && (size < 18 || view.getUint16(start + 16, true) !== size - 18))
          throw new Error('PCM WAV 확장 형식의 크기가 올바르지 않습니다.');
      } else if (kind === 'data') {
        if (dataSeen) throw new Error('WAV 데이터 청크는 하나만 지원합니다.');
        dataSeen = true;
        dataBytes = size;
      }
      const next = end + (size & 1);
      if (next > bytes.byteLength) throw new Error('WAV 청크의 패딩 바이트가 없습니다.');
      offset = next;
    }
    if (!formatSeen || !dataSeen || !dataBytes || channels < 1 || channels > 2 || sampleRate < 8000 || sampleRate > 48000 || ![8, 16].includes(bits))
      throw new Error('WAV는 8~48 kHz, 1~2채널, 8/16비트 PCM이어야 합니다.');
    const bytesPerFrame = channels * (bits / 8);
    if (blockAlign !== bytesPerFrame || byteRate !== sampleRate * bytesPerFrame || dataBytes % bytesPerFrame !== 0)
      throw new Error('PCM WAV의 샘플 속도, 정렬 또는 데이터 길이가 일치하지 않습니다.');
    const durationMS = Math.floor(dataBytes / bytesPerFrame) * 1000 / sampleRate;
    const durationIntegerMS = Math.floor(durationMS);
    if (durationIntegerMS === 0 || durationIntegerMS > 120000)
      throw new Error('WAV 재생 길이는 1 ms~120초까지 지원합니다.');
    return {sampleRate, channels, bitsPerSample:bits, dataBytes, durationMS:durationIntegerMS};
  }

  function inspectBase64(value) { return inspectWAV(bytesFromBase64(value)); }

  function encodeFile(name, input) {
    if (typeof name !== 'string' || !name.trim() || [...name.trim()].length > 80)
      throw new Error('에셋 이름은 1~80자로 입력하세요.');
    const bytes = input instanceof Uint8Array ? input : new Uint8Array(input);
    const info = inspectWAV(bytes);
    return {name:name.trim(), audioWav:toBase64(bytes), info};
  }

  function validateLibrary(assets) {
    const audio = assets.filter(asset => asset?.kind === 'audio');
    if (audio.length > MAX_ASSETS) throw new Error(`프로젝트 WAV 오디오는 ${MAX_ASSETS}개까지 저장할 수 있습니다.`);
    const base64Bytes = audio.reduce((total, asset) => total + (typeof asset.audioWav === 'string' ? asset.audioWav.length : 0), 0);
    if (base64Bytes > MAX_BASE64_BYTES) throw new Error(`프로젝트 WAV 에셋은 합계 ${MAX_BASE64_BYTES >> 20} MiB까지 저장할 수 있습니다.`);
  }

  globalThis.VibeAudioAssets = {MAX_FILE_BYTES, MAX_ASSETS, MAX_BASE64_BYTES, bytesFromBase64, toBase64, inspectWAV, inspectBase64, encodeFile, validateLibrary};
})();
