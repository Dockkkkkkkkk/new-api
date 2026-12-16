const MODEL_RESOLUTIONS = {
  "seedance2.5-480p-token-no-video": "480p",
  "seedance2.5-480p-token-with-video": "480p",
  "seedance2.5-720p-token-no-video": "720p",
  "seedance2.5-720p-token-with-video": "720p",
  "seedance2.5-1080p-token-no-video": "1080p",
  "seedance2.5-1080p-token-with-video": "1080p",
  "seedance2-mini-480p-token-no-video": "480p",
  "seedance2-mini-480p-token-with-video": "480p",
  "seedance2-mini-720p-token-no-video": "720p",
  "seedance2-mini-720p-token-with-video": "720p",
  "seedance2-fast-480p-token-no-video": "480p",
  "seedance2-fast-480p-token-with-video": "480p",
  "seedance2-fast-720p-token-no-video": "720p",
  "seedance2-fast-720p-token-with-video": "720p",
  "seedance2-4k-token-no-video": "4k",
  "seedance2-4k-token-with-video": "4k",
  "seedance2-480p-token-no-video": "480p",
  "seedance2-480p-token-with-video": "480p",
  "seedance2-720p-token-no-video": "720p",
  "seedance2-720p-token-with-video": "720p",
  "seedance2-1080p-token-no-video": "1080p",
  "seedance2-1080p-token-with-video": "1080p",
};

const RESOLUTIONS = ["480p", "720p", "1080p", "4k"];
const ASPECT_RATIOS = ["21:9", "16:9", "4:3", "1:1", "3:4", "9:16", "adaptive"];
// The supplier manual gives explicit size aliases for 720p only. Other tiers
// are selected by the model ID, so do not infer arbitrary pixel mappings.
const SIZE_RESOLUTIONS = { "1280x720": "720p", "720x1280": "720p" };
// Gemini Omni derives its upstream size from the public aspect ratio on 720p.
const GEMINI_ASPECT_SIZES = { "9:16": "720x1280", "16:9": "1280x720" };

// TA's non-Seedance video group bills by actual output/input seconds. The
// supplier returns these two usage facts for every model in this group.
const SECOND_USAGE_SCHEMA = {
  output_seconds: {
    type: "number",
    unit: "second",
    description: { en: "Output video unit price", zh: "输出视频单价" },
  },
  input_seconds: {
    type: "number",
    unit: "second",
    description: { en: "Input video unit price", zh: "输入视频单价" },
  },
  // Kling and the Max Plan catalogue price a reference-video request differently
  // from a text-only one, so the completion must state whether a reference video
  // was actually supplied.
  has_reference_video: {
    type: "boolean",
    description: { en: "Reference video supplied", zh: "请求包含参考视频" },
  },
};

// PAI's per-second expressions use the supplier's own fact names. Keep the
// output/input aliases above for existing models and add the supplier names so
// its published expressions can be imported verbatim.
const PAI_SECOND_USAGE_SCHEMA = Object.assign({}, SECOND_USAGE_SCHEMA, {
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
  reference_seconds: {
    type: "number",
    unit: "second",
    description: { en: "Reference video unit price", zh: "参考视频单价" },
  },
  has_reference_video: {
    type: "boolean",
    description: { en: "Reference video supplied", zh: "请求包含参考视频" },
  },
});

// Family-level request contract shared by the per-second models. Resolution is
// locked by the model ID, exactly as for the token models above.
const SECOND_FAMILIES = {
  happyhorse: {
    minSeconds: 3,
    maxSeconds: 15,
    autoSeconds: false,
    aspects: ["16:9", "9:16", "1:1", "4:3", "3:4"],
    defaultAspect: "16:9",
    maxImages: 9,
    maxVideos: 0,
    maxAudios: 0,
    imageRoles: ["first_frame", "reference_image"],
    videoMode: "forbidden",
    framePair: false,
    framesExclusiveWithVideo: false,
    audioRequiresMedia: false,
    adaptiveWithFrames: false,
    adaptiveWithoutMediaBlocked: false,
  },
  grok: {
    minSeconds: 1,
    maxSeconds: 15,
    autoSeconds: false,
    aspects: ["1:1", "16:9", "9:16", "3:2", "2:3"],
    defaultAspect: "16:9",
    maxImages: 7,
    maxVideos: 0,
    maxAudios: 0,
    imageRoles: ["first_frame", "reference_image"],
    videoMode: "forbidden",
    framePair: false,
    framesExclusiveWithVideo: false,
    audioRequiresMedia: false,
    adaptiveWithFrames: false,
    adaptiveWithoutMediaBlocked: false,
  },
  wan: {
    minSeconds: 2,
    maxSeconds: 30,
    autoSeconds: true,
    aspects: ["adaptive", "16:9", "9:16", "1:1", "4:3", "3:4"],
    defaultAspect: "16:9",
    maxImages: 10,
    maxVideos: 5,
    maxAudios: 5,
    imageRoles: ["first_frame", "last_frame", "reference_image"],
    videoMode: "optional",
    framePair: true,
    framesExclusiveWithVideo: true,
    audioRequiresMedia: true,
    adaptiveWithFrames: false,
    adaptiveWithoutMediaBlocked: false,
  },
  kling: {
    minSeconds: 3,
    maxSeconds: 30,
    autoSeconds: false,
    aspects: ["auto", "16:9", "9:16", "1:1", "21:9"],
    defaultAspect: "auto",
    maxImages: 10,
    maxVideos: 5,
    maxAudios: 0,
    imageRoles: ["first_frame", "last_frame", "reference_image"],
    videoMode: "by-model",
    framePair: true,
    framesExclusiveWithVideo: true,
    audioRequiresMedia: false,
    adaptiveWithFrames: false,
    adaptiveWithoutMediaBlocked: false,
  },
  minimax: {
    minSeconds: 5,
    maxSeconds: 15,
    autoSeconds: false,
    aspects: ["21:9", "16:9", "4:3", "1:1", "3:4", "9:16", "adaptive"],
    defaultAspect: "16:9",
    maxImages: 9,
    maxVideos: 3,
    maxAudios: 3,
    maxTotalMaterials: 12,
    imageRoles: ["first_frame", "last_frame", "reference_image"],
    videoMode: "optional",
    framePair: true,
    framesExclusiveWithVideo: false,
    audioRequiresMedia: true,
    adaptiveWithFrames: true,
    adaptiveWithoutMediaBlocked: true,
  },
};

// Exact model ID -> [family, locked resolution]. Keep this list aligned with
// the supplier's TA-其他视频模型分组 pricing records.
const SECOND_MODELS = {
  "happyhorse1.1-720p-second": ["happyhorse", "720p"],
  "happyhorse1.1-1080p-second": ["happyhorse", "1080p"],
  "happyhorse1.1-720p-edit-second": ["happyhorse", "720p"],
  "grok-video1.5-480p-second": ["grok", "480p"],
  "grok-video1.5-720p-second": ["grok", "720p"],
  "wan3.0-video-480p": ["wan", "480p"],
  "wan3.0-video-720p": ["wan", "720p"],
  "wan3.0-video-1080p": ["wan", "1080p"],
  "wan3.0-video-prime-480p": ["wan", "480p"],
  "wan3.0-video-prime-720p": ["wan", "720p"],
  "wan3.0-video-prime-1080p": ["wan", "1080p"],
  "kling4-720p-second-no-video": ["kling", "720p"],
  "kling4-720p-second-with-video": ["kling", "720p"],
  "kling4-1080p-second-no-video": ["kling", "1080p"],
  "kling4-1080p-second-with-video": ["kling", "1080p"],
  "minimax-h3-max-480p-second": ["minimax", "480p"],
  "minimax-h3-max-768p-second": ["minimax", "768p"],
  "minimax-h3-max-1080p-second": ["minimax", "1080p"],
};

// The supplier's new video-line specs. MiniMax and Muse bill per output
// second and accept resolution/aspect_ratio; the first-last-frame MiniMax
// models take two images in order. Omni bills per finished video and accepts
// size (720p only) plus optional first/last images.
const VIDEO_LINE_SECOND_MODELS = {
  "MiniMax-H3-Max-480p": { family: "minimax", resolution: "480p", firstLast: false },
  "MiniMax-H3-Max-480p-first-last-frame": { family: "minimax", resolution: "480p", firstLast: true },
  "MiniMax-H3-Max-768p": { family: "minimax", resolution: "768p", firstLast: false },
  "MiniMax-H3-Max-768p-first-last-frame": { family: "minimax", resolution: "768p", firstLast: true },
  "muse-video-720p": { family: "muse", resolution: "720p", firstLast: false },
};

const VIDEO_LINE_SECOND_FAMILIES = {
  minimax: {
    minSeconds: 5,
    maxSeconds: 15,
    aspects: ["21:9", "16:9", "4:3", "1:1", "3:4", "9:16"],
    defaultAspect: "16:9",
    maxImages: 2,
  },
  muse: {
    minSeconds: 10,
    maxSeconds: 30,
    fixedSeconds: [10, 20, 30],
    aspects: ["16:9", "9:16", "1:1", "4:3", "3:4"],
    defaultAspect: "16:9",
    maxImages: 0,
  },
};

const VIDEO_LINE_CALL_MODELS = {
  "gemini-omni-1.1-flash-720p-10s": { resolution: "720p", firstLast: false },
  "gemini-omni-1.1-flash-720p-10s-first-last-frame": { resolution: "720p", firstLast: true },
  "gemini-omni-1.1-flash-1080p-10s": { resolution: "1080p", firstLast: false },
  "gemini-omni-1.1-flash-1080p-10s-first-last-frame": { resolution: "1080p", firstLast: true },
  "gemini-omni-1.2-flash-720p-10s": { resolution: "720p", firstLast: false },
  "gemini-omni-1.2-flash-720p-15s": { resolution: "720p", firstLast: false },
};

// MiniMax/Muse expressions read the requested seconds directly. Omni's
// expressions are fixed per-video prices and need no usage facts.
const VIDEO_LINE_SECOND_USAGE_SCHEMA = {
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
};

// The supplier's video-edit endpoint has its own contract (action=video-edit,
// url, prompt, resolution, audio_setting) and rejects the per-second fields.
const SECOND_MODEL_OPTIONS = {
  "happyhorse1.1-720p-edit-second": { videoEdit: true },
};

// PAI's Seedance group bills either per successful task or per billed second.
// Its published duration ranges are used where confirmed; the seven records
// the supplier marked "待确认" keep only a sanity bound and let the upstream
// reject an out-of-contract duration.
const PAI_MODELS = {
  "seedance2-fast-720p-once-1": { kind: "call", minSeconds: 5, maxSeconds: 15 },
  "seedance2-fast-720p-once-2": { kind: "call", minSeconds: 5, maxSeconds: 60, rangeUnconfirmed: true },
  "seedance2-fast-720p-once-3": { kind: "call", minSeconds: 5, maxSeconds: 15 },
  "seedance2-fast-720p-once-4": { kind: "call", minSeconds: 5, maxSeconds: 15 },
  "seedance2-480p-once": { kind: "call", minSeconds: 5, maxSeconds: 15 },
  "seedance2-1080p-once": { kind: "call", minSeconds: 5, maxSeconds: 15 },
  "seedance2-720p-once-1": { kind: "call", minSeconds: 5, maxSeconds: 15, maxVideos: 0 },
  "seedance2-720p-once-2": { kind: "call", minSeconds: 5, maxSeconds: 60, rangeUnconfirmed: true, maxVideos: 0 },
  "seedance2-720p-once-3": { kind: "call", minSeconds: 5, maxSeconds: 15 },
  "seedance2.5-720p-once": { kind: "call", minSeconds: 5, maxSeconds: 30 },
  "seedance2-mini-480p-second": { kind: "second", minSeconds: 5, maxSeconds: 15 },
  "seedance2-mini-720p-second": { kind: "second", minSeconds: 5, maxSeconds: 15 },
  "seedance2-fast-480p-second-1": { kind: "second", minSeconds: 5, maxSeconds: 15 },
  "seedance2-fast-480p-second-2": { kind: "second", minSeconds: 5, maxSeconds: 60, rangeUnconfirmed: true },
  "seedance2-fast-720p-second-1": { kind: "second", minSeconds: 5, maxSeconds: 15 },
  "seedance2-fast-720p-second-2": { kind: "second", minSeconds: 5, maxSeconds: 60, rangeUnconfirmed: true },
  "seedance2-480p-second-1": { kind: "second", minSeconds: 5, maxSeconds: 15 },
  "seedance2-480p-second-2": { kind: "second", minSeconds: 5, maxSeconds: 60, rangeUnconfirmed: true },
  "seedance2-480p-second-3": { kind: "second", minSeconds: 5, maxSeconds: 15 },
  "seedance2-720p-second-1": { kind: "second", minSeconds: 5, maxSeconds: 15 },
  "seedance2-720p-second-2": { kind: "second", minSeconds: 5, maxSeconds: 60, rangeUnconfirmed: true },
  "seedance2-1080p-second-1": { kind: "second", minSeconds: 5, maxSeconds: 15 },
  "seedance2-1080p-second-2": { kind: "second", minSeconds: 5, maxSeconds: 60, rangeUnconfirmed: true },
  "seedance2-4k-second": { kind: "second", minSeconds: 5, maxSeconds: 15 },
  "seedance2.5-480p-second-1": { kind: "second", minSeconds: 5, maxSeconds: 30 },
  "seedance2.5-480p-second-2": { kind: "second", minSeconds: 5, maxSeconds: 30 },
  "seedance2.5-480p-second-3": { kind: "second", minSeconds: 5, maxSeconds: 30 },
  "seedance2.5-480p-second-4": { kind: "second", minSeconds: 5, maxSeconds: 30 },
  "seedance2.5-720p-second-1": { kind: "second", minSeconds: 5, maxSeconds: 30 },
  "seedance2.5-720p-second-2": { kind: "second", minSeconds: 5, maxSeconds: 30 },
  "seedance2.5-720p-second-3": { kind: "second", minSeconds: 5, maxSeconds: 30 },
  "seedance2.5-1080p-second-1": { kind: "second", minSeconds: 5, maxSeconds: 30 },
  "seedance2.5-flash-480p-second-1": { kind: "second", minSeconds: 5, maxSeconds: 30, flash: true },
  "seedance2.5-flash-720p-second-1": { kind: "second", minSeconds: 5, maxSeconds: 30, flash: true },
  "seedance2.5-flash-720p-second-2": { kind: "second", minSeconds: 5, maxSeconds: 30, flash: true, maxVideos: 0 },
  "seedance2.5-flash-480p-once-1": { kind: "call", minSeconds: 5, maxSeconds: 30, flash: true },
  "seedance2.5-flash-720p-once-1": { kind: "call", minSeconds: 5, maxSeconds: 30, flash: true },
  "seedance2.5-flash-480p-once-2": { kind: "call", minSeconds: 5, maxSeconds: 30, flash: true, maxVideos: 0 },
  "seedance2.5-flash-720p-once-2": { kind: "call", minSeconds: 5, maxSeconds: 30, flash: true, maxVideos: 0 },
  "wan3-480p-second-1": { kind: "second", minSeconds: 2, maxSeconds: 30 },
  "wan3-480p-second-2": { kind: "second", minSeconds: 2, maxSeconds: 30 },
  "wan3-720p-second-1": { kind: "second", minSeconds: 2, maxSeconds: 30 },
  "wan3-720p-second-2": { kind: "second", minSeconds: 2, maxSeconds: 30 },
  "wan3-1080p-second": { kind: "second", minSeconds: 2, maxSeconds: 30 },
  "wan3-720p-once": { kind: "call", minSeconds: 2, maxSeconds: 30 },
  "wan3-1080p-once": { kind: "call", minSeconds: 2, maxSeconds: 30 },
  "seedance2-fast-480p-once-1": { kind: "call", minSeconds: 5, maxSeconds: 15 },
  "seedance2.5-480p-once-1": { kind: "call", minSeconds: 5, maxSeconds: 30 },
  "seedance2.5-720p-once-2": { kind: "call", minSeconds: 5, maxSeconds: 30 },
  "magi2-1080p-once-1": { kind: "call", minSeconds: 5, maxSeconds: 30 },
  "magi2-1080p-second-1": { kind: "second", minSeconds: 5, maxSeconds: 30 },
  "seedance2-720p-second-3": { kind: "second", minSeconds: 5, maxSeconds: 15 },
  "seedance2-fast-480p-second-3": { kind: "second", minSeconds: 5, maxSeconds: 15 },
  "seedance2-fast-720p-second-3": { kind: "second", minSeconds: 5, maxSeconds: 15 },
  "seedance2.5-480p-second-5": { kind: "second", minSeconds: 5, maxSeconds: 30 },
  "seedance2.5-720p-second-4": { kind: "second", minSeconds: 5, maxSeconds: 30 },
  "seedance2.5-pro-4k-second-1": { kind: "second", minSeconds: 5, maxSeconds: 30 },
};

const PAI_CALL_MODELS = Object.keys(PAI_MODELS).filter((model) => PAI_MODELS[model].kind === "call");
const PAI_SECOND_MODELS = Object.keys(PAI_MODELS).filter((model) => PAI_MODELS[model].kind === "second");

// Nano Banana image models use the same asynchronous video endpoints as the
// video models: POST /v1/videos creates the task and GET /v1/videos/{task_id}
// reports it. The model ID fixes the output resolution.
const BANANA_MODELS = {
  "Nano Banana 2.1 1K": "1K",
  "Nano Banana 2.1 2K": "2K",
  "Nano Banana 2.1 4K": "4K",
  "Nano Banana Pro 1K": "1K",
  "Nano Banana Pro 2K": "2K",
  "Nano Banana Pro 4K": "4K",
};
const BANANA_REQUEST_FIELDS = ["model", "prompt", "aspect_ratio", "n"];

const REQUEST_FIELDS = [
  "model",
  "prompt",
  "n",
  "seconds",
  "duration",
  "aspect_ratio",
  "resolution",
  "size",
  "video_operation",
  "images",
  "image_with_roles",
  "video_with_roles",
  "audio_with_roles",
];
const CONTENT_USER_AGENT = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36";
const VIDEO_USAGE_SCHEMA = {
  tokens: {
    type: "number",
    unit: "token",
    description: { en: "Video generation token unit price", zh: "视频生成 Token 单价" },
  },
  // The supplier's tiered video expressions bill per output second and, when a
  // reference video is attached, per reference second. Declaring these keys on
  // the base schema keeps every model profile (including per-call and fallback
  // models) able to import an upstream expression that references them.
  seconds: {
    type: "number",
    unit: "second",
    description: { en: "Video generation unit price", zh: "视频生成单价" },
  },
  output_seconds: {
    type: "number",
    unit: "second",
    description: { en: "Output video unit price", zh: "输出视频单价" },
  },
  input_seconds: {
    type: "number",
    unit: "second",
    description: { en: "Input video unit price", zh: "输入视频单价" },
  },
  reference_seconds: {
    type: "number",
    unit: "second",
    description: { en: "Reference video unit price", zh: "参考视频单价" },
  },
  has_reference_video: {
    type: "boolean",
    description: { en: "Reference video supplied", zh: "请求包含参考视频" },
  },
  resolution: {
    enum: RESOLUTIONS,
    description: { en: "Output video resolution", zh: "输出视频分辨率" },
  },
  video_input: {
    enum: ["none", "video"],
    enumLabels: {
      none: { en: "No reference video", zh: "无参考视频" },
      video: { en: "With reference video", zh: "有参考视频" },
    },
    description: { en: "Reference video input", zh: "参考视频输入" },
  },
};
// Nano Banana always produces the single image requested by n=1.
const BANANA_USAGE_SCHEMA = {
  image_count: {
    type: "number",
    unit: "count",
    description: { en: "Image generation unit price", zh: "图片生成单价" },
  },
};

function videoUsageExamples(resolution, videoInput) {
  const inputLabel = videoInput === "video" ? "reference video" : "no reference video";
  return [
    {
      label: "100k tokens · " + resolution + " · " + inputLabel,
      facts: {
        tokens: 100000,
        resolution: resolution,
        video_input: videoInput,
        seconds: 0,
        output_seconds: 0,
        input_seconds: 0,
        reference_seconds: 0,
        has_reference_video: videoInput === "video",
      },
    },
  ];
}

function usageProfiles() {
  const profiles = [];
  for (const resolution of RESOLUTIONS) {
    for (const videoInput of ["none", "video"]) {
      const models = Object.keys(MODEL_RESOLUTIONS).filter(function (model) {
        return MODEL_RESOLUTIONS[model] === resolution && model.endsWith(videoInput === "video" ? "-with-video" : "-no-video");
      });
      profiles.push({
        models: models,
        schema: Object.assign({}, VIDEO_USAGE_SCHEMA, {
          resolution: {
            enum: [resolution],
            description: VIDEO_USAGE_SCHEMA.resolution.description,
          },
          video_input: {
            enum: [videoInput],
            description: VIDEO_USAGE_SCHEMA.video_input.description,
          },
        }),
        examples: videoUsageExamples(resolution, videoInput),
      });
    }
  }
  profiles.push({
    models: Object.keys(SECOND_MODELS),
    schema: SECOND_USAGE_SCHEMA,
    examples: [
      {
        label: "5s output · no input video",
        facts: { output_seconds: 5, input_seconds: 0, has_reference_video: false },
      },
    ],
  });
  profiles.push({
    models: PAI_CALL_MODELS,
    // Per-call models are priced per finished video, but the supplier may still
    // attach a reference-second fact to the completion event, so the profile
    // declares the same usage facts as the per-second catalogue.
    schema: PAI_SECOND_USAGE_SCHEMA,
    examples: [
      {
        label: "5s video · no reference video",
        facts: { seconds: 5, reference_seconds: 0, output_seconds: 5, input_seconds: 0, has_reference_video: false },
      },
    ],
  });
  profiles.push({
    models: PAI_SECOND_MODELS,
    schema: PAI_SECOND_USAGE_SCHEMA,
    examples: [
      {
        label: "5s output · no input video",
        facts: { seconds: 5, reference_seconds: 0, output_seconds: 5, input_seconds: 0, has_reference_video: false },
      },
    ],
  });
  profiles.push({
    models: Object.keys(VIDEO_LINE_SECOND_MODELS),
    schema: VIDEO_LINE_SECOND_USAGE_SCHEMA,
    examples: [
      {
        label: "5s output",
        facts: { seconds: 5 },
      },
    ],
  });
  profiles.push({
    models: Object.keys(VIDEO_LINE_CALL_MODELS),
    schema: {},
  });
  profiles.push({
    models: Object.keys(BANANA_MODELS),
    schema: BANANA_USAGE_SCHEMA,
    examples: [
      {
        label: "1 image",
        facts: { image_count: 1 },
      },
    ],
  });
  // Display-name calls resolve to the same family profile as their API id, so
  // the pricing validator must find the facts under both spellings.
  for (const [displayName, target] of Object.entries(DISPLAY_MODEL_TARGETS)) {
    const profile = profiles.find((candidate) => candidate.models.includes(target));
    if (profile && !profile.models.includes(displayName)) profile.models.push(displayName);
  }
  return profiles;
}

const DISPLAY_MODEL_TARGETS = {
  "Seedance 2.0 480P": "seedance2-480p-second-1",
  "Seedance 2.0 720P": "seedance2-720p-second-1",
  "Seedance 2.0 1080P": "seedance2-1080p-second-1",
  "Seedance 2.0 4K": "seedance2-4k-second",
  "Seedance 2.0 Fast 480P": "seedance2-fast-480p-second-1",
  "Seedance 2.0 Fast 720P": "seedance2-fast-720p-second-1",
  "Seedance 2.0 Mini 480P": "seedance2-mini-480p-second",
  "Seedance 2.0 Mini 720P": "seedance2-mini-720p-second",
  "Seedance 2.5 480P": "seedance2.5-480p-second-1",
  "Seedance 2.5 720P": "seedance2.5-720p-second-1",
  "Seedance 2.5 1080P": "seedance2.5-1080p-second-1",
  "Seedance 2.5 Flash 480P": "seedance2.5-flash-480p-second-1",
  "Seedance 2.5 Flash 720P": "seedance2.5-flash-720p-second-1",
  "Seedance 2.5 Pro 4K": "seedance2.5-pro-4k-second-1",
  "Seedance 2.0 720P（Max Plan）": "seedance2-720p-once-1",
  "Seedance 2.0 1080P（Max Plan）": "seedance2-1080p-once",
  "Seedance 2.0 Fast 480P（Max Plan）": "seedance2-fast-480p-once-1",
  "Seedance 2.0 Fast 720P（Max Plan）": "seedance2-fast-720p-once-1",
  "Seedance 2.5 480P（Max Plan）": "seedance2.5-480p-once-1",
  "Seedance 2.5 720P（Max Plan）": "seedance2.5-720p-once",
  "Seedance 2.5 Flash 480P（Max Plan）": "seedance2.5-flash-480p-once-2",
  "Seedance 2.5 Flash 720P（Max Plan）": "seedance2.5-flash-720p-once-2",
  "Wan 3.0 480P": "wan3-480p-second-1",
  "Wan 3.0 720P": "wan3-720p-second-1",
  "Wan 3.0 1080P": "wan3-1080p-second",
  "Wan 3.0 720P（Max Plan）": "wan3-720p-once",
  "Wan 3.0 1080P（Max Plan）": "wan3-1080p-once",
  "Wan 3.0 Standard 480P": "wan3.0-video-480p",
  "Wan 3.0 Standard 720P": "wan3.0-video-720p",
  "Wan 3.0 Standard 1080P": "wan3.0-video-1080p",
  "Wan 3.0 Prime 480P": "wan3.0-video-prime-480p",
  "Wan 3.0 Prime 720P": "wan3.0-video-prime-720p",
  "Wan 3.0 Prime 1080P": "wan3.0-video-prime-1080p",
  "Kling 4.0 720P": "kling4-720p-second-no-video",
  "Kling 4.0 1080P": "kling4-1080p-second-no-video",
  "HappyHorse 1.1 720P": "happyhorse1.1-720p-second",
  "HappyHorse 1.1 1080P": "happyhorse1.1-1080p-second",
  "HappyHorse 1.1 Edit 720P": "happyhorse1.1-720p-edit-second",
  "Grok Video 1.5 720P": "grok-video1.5-720p-second",
  "Magi 2 1080P": "magi2-1080p-second-1",
  "Magi 2 1080P（Max Plan）": "magi2-1080p-once-1",
};

const DISPLAY_MODEL_NAMES = Object.keys(DISPLAY_MODEL_TARGETS);

function isDisplayModel(model) {
  return typeof model === "string" && Object.prototype.hasOwnProperty.call(DISPLAY_MODEL_TARGETS, model);
}

export const meta = {
  apiVersion: 1,
  key: "supplyvideo",
  name: "Supply Video",
  description: {
    en: "Seedance, video-line and Nano Banana generation through a supplier gateway",
    zh: "通过供应商网关生成 Seedance、视频线路和 Nano Banana 内容",
  },
  version: "1.5.4",
  author: { name: "QuantumNous" },
  models: Object.keys(MODEL_RESOLUTIONS).concat(
    Object.keys(SECOND_MODELS),
    PAI_CALL_MODELS,
    PAI_SECOND_MODELS,
    Object.keys(BANANA_MODELS),
    Object.keys(VIDEO_LINE_SECOND_MODELS),
    Object.keys(VIDEO_LINE_CALL_MODELS),
    DISPLAY_MODEL_NAMES,
  ),
  fetchMode: "per_task",
  upstreams: ["vendor", "new_api"],
  allowedHosts: ["cdn.paisio.online", "files.toapis.xyz", "ark-acg-cn-beijing.tos-cn-beijing.volces.com", "gateway.megarichglobal.com"],
  usageSchema: VIDEO_USAGE_SCHEMA,
  usageExamples: videoUsageExamples("480p", "none"),
  usageProfiles: usageProfiles(),
  protocols: ["openai_video"],
};

function objectValue(value) {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

// The supplier renamed its video catalogue to display names ("Seedance 2.0 720P",
// "Wan 3.0 480P", ...) and kept the old API ids as routing aliases. Both spellings
// must resolve to the same capability profile here, otherwise a channel that
// synced the new upstream list would be claimed by this plugin but rejected by
// modelProfile. Each entry maps the display name to the exact API id whose
// family/resolution profile already exists below.

function isKnownModel(model) {
  return (
    typeof model === "string" &&
    (Object.prototype.hasOwnProperty.call(MODEL_RESOLUTIONS, model) ||
      Object.prototype.hasOwnProperty.call(SECOND_MODELS, model) ||
      Object.prototype.hasOwnProperty.call(PAI_MODELS, model) ||
      Object.prototype.hasOwnProperty.call(BANANA_MODELS, model) ||
      Object.prototype.hasOwnProperty.call(VIDEO_LINE_SECOND_MODELS, model) ||
      Object.prototype.hasOwnProperty.call(VIDEO_LINE_CALL_MODELS, model) ||
      isDisplayModel(model))
  );
}

function isBananaModel(model) {
  return typeof model === "string" && Object.prototype.hasOwnProperty.call(BANANA_MODELS, model);
}

function isVideoLineSecondModel(model) {
  return typeof model === "string" && Object.prototype.hasOwnProperty.call(VIDEO_LINE_SECOND_MODELS, model);
}

function isVideoLineCallModel(model) {
  return typeof model === "string" && Object.prototype.hasOwnProperty.call(VIDEO_LINE_CALL_MODELS, model);
}

// Display names resolve to the same family profile as their API id, so the
// billing predicates must inspect the resolved id rather than the spelling the
// caller used.
function resolveTargetModel(model) {
  return isDisplayModel(model) ? DISPLAY_MODEL_TARGETS[model] : model;
}

function isPaiSecondModel(model) {
  const resolved = resolveTargetModel(model);
  return (
    typeof resolved === "string" &&
    Object.prototype.hasOwnProperty.call(PAI_MODELS, resolved) &&
    PAI_MODELS[resolved].kind === "second"
  );
}

function isPaiCallModel(model) {
  const resolved = resolveTargetModel(model);
  return (
    typeof resolved === "string" &&
    Object.prototype.hasOwnProperty.call(PAI_MODELS, resolved) &&
    PAI_MODELS[resolved].kind === "call"
  );
}

function modelProfile(model) {
  if (isDisplayModel(model)) {
    const base = modelProfile(DISPLAY_MODEL_TARGETS[model]);
    // The supplier's formal video route enforces a 5 second floor for the
    // Seedance and Magi catalogue. Wan, Kling, HappyHorse and Grok keep their
    // family minimums so a documented shorter duration is not blocked locally.
    const needsFiveSecondFloor = model.indexOf("Seedance") === 0 || model.indexOf("Magi") === 0;
    const isPaiWanDisplay =
      model.indexOf("Wan 3.0") === 0 && (base.billing === "pai_second" || base.billing === "pai_call");
    return Object.assign({}, base, {
      displayModel: true,
      minSeconds: needsFiveSecondFloor ? Math.max(base.minSeconds || 0, 5) : base.minSeconds,
      // The renamed Seedance and PAI Wan catalogue no longer accepts
      // aspect_ratio at all; TA Wan display models (Standard/Prime -> wan3.0-video-*) keep their aspect support.
      omitAspectRatio: model.indexOf("Seedance") === 0 || isPaiWanDisplay,
      // The supplier merged Kling's text/image and reference-video variants into
      // one display model, so a reference video stays optional there.
      videoMode: model.indexOf("Kling ") === 0 ? "optional" : base.videoMode,
    });
  }
  if (typeof model === "string" && Object.prototype.hasOwnProperty.call(PAI_MODELS, model)) {
    const record = PAI_MODELS[model];
    const seedance25 = model.startsWith("seedance2.5-");
    const flash = record.flash === true;
    const wan3 = model.startsWith("wan3-");
    return {
      billing: record.kind === "call" ? "pai_call" : "pai_second",
      // Wan 3.0 reuses the PAI billing records but takes the Wan field shape.
      family: model.startsWith("wan3-") ? "wan" : "pai",
      minSeconds: record.minSeconds,
      maxSeconds: record.maxSeconds,
      rangeUnconfirmed: record.rangeUnconfirmed === true,
      maxImages: wan3 ? 10 : flash ? 10 : seedance25 ? 30 : 9,
      maxVideos: record.maxVideos !== undefined ? record.maxVideos : wan3 ? 5 : flash ? 5 : seedance25 ? 10 : 3,
      maxAudios: wan3 ? 5 : flash ? 5 : seedance25 ? 10 : 3,
      imageRoles: ["first_frame", "last_frame", "reference_image"],
      videoMode: "optional",
      framePair: true,
      framesExclusiveWithVideo: false,
      audioRequiresMedia: false,
    };
  }
  if (typeof model === "string" && Object.prototype.hasOwnProperty.call(VIDEO_LINE_SECOND_MODELS, model)) {
    const entry = VIDEO_LINE_SECOND_MODELS[model];
    const family = VIDEO_LINE_SECOND_FAMILIES[entry.family];
    return Object.assign({}, family, {
      billing: "video_line_second",
      family: entry.family,
      resolution: entry.resolution,
      firstLast: entry.firstLast === true,
    });
  }
  if (typeof model === "string" && Object.prototype.hasOwnProperty.call(VIDEO_LINE_CALL_MODELS, model)) {
    const entry = VIDEO_LINE_CALL_MODELS[model];
    return {
      billing: "video_line_call",
      family: "omni",
      resolution: entry.resolution,
      firstLast: entry.firstLast === true,
    };
  }
  if (isBananaModel(model)) {
    return {
      billing: "banana_image",
      family: "banana",
      resolution: BANANA_MODELS[model],
    };
  }
  if (typeof model === "string" && Object.prototype.hasOwnProperty.call(SECOND_MODELS, model)) {
    const entry = SECOND_MODELS[model];
    const family = SECOND_FAMILIES[entry[0]];
    const withVideo = model.endsWith("-with-video");
    const videoMode = family.videoMode === "by-model" ? (withVideo ? "required" : "forbidden") : family.videoMode;
    const options = SECOND_MODEL_OPTIONS[model] || {};
    return Object.assign({}, family, options, {
      billing: options.videoEdit ? "video_edit" : "second",
      family: entry[0],
      resolution: entry[1],
      withVideo: withVideo,
      videoMode: videoMode,
    });
  }
  if (typeof model !== "string" || !Object.prototype.hasOwnProperty.call(MODEL_RESOLUTIONS, model)) throw new Error("model is not supported by Supply Video");
  const seedance25 = model.startsWith("seedance2.5-");
  return {
    billing: "token",
    resolution: MODEL_RESOLUTIONS[model],
    withVideo: model.endsWith("-with-video"),
    maxImages: seedance25 ? 30 : 9,
    maxVideos: seedance25 ? 10 : 3,
    minSeconds: 4,
    maxSeconds: seedance25 ? 30 : 15,
  };
}

function profileModelFor(declaredModel, upstreamModel) {
  return isKnownModel(upstreamModel) ? upstreamModel : declaredModel;
}

function unwrapData(body) {
  if (!objectValue(body)) return null;
  return objectValue(body.data) ? body.data : body;
}

function optionalURL(value, field) {
  if (typeof value !== "string" || !value.trim() || value.trim() !== value || !/^https?:\/\/[^\s/?#]+(?:[/?#][^\s]*)?$/i.test(value))
    throw new Error(field + ".url must be an HTTP or HTTPS URL");
  return value;
}

function roleItems(value, field, allowedRoles, maxCount) {
  if (value === undefined) return [];
  if (!Array.isArray(value)) throw new Error(field + " must be an array");
  if (value.length > maxCount) throw new Error(field + " supports at most " + maxCount + " items");
  const seen = new Set();
  const counts = {};
  const items = [];
  for (const item of value) {
    if (!objectValue(item)) throw new Error(field + " items must be objects");
    for (const key of Object.keys(item)) {
      if (key !== "url" && key !== "role") throw new Error(field + " items may contain only url and role");
    }
    if (typeof item.role !== "string" || !allowedRoles.includes(item.role)) throw new Error(field + ".role is not supported");
    const url = optionalURL(item.url, field);
    if (seen.has(url)) throw new Error(field + " contains a duplicate URL");
    seen.add(url);
    counts[item.role] = (counts[item.role] || 0) + 1;
    if (["first_frame", "last_frame"].includes(item.role) && counts[item.role] > 1) throw new Error(field + " may contain only one " + item.role);
    items.push({ url: url, role: item.role });
  }
  if (counts.last_frame && !counts.first_frame) throw new Error("last_frame requires first_frame");
  return items;
}

// MiniMax and Gemini Omni take one ordered image list: first frame, then last frame.
function orderedFrameURLs(items) {
  return items
    .filter((item) => item.role === "first_frame")
    .concat(items.filter((item) => item.role === "last_frame"))
    .map((item) => item.url);
}

function normalizeSecondRequest(request, declaredModel, profile) {
  for (const key of Object.keys(request)) {
    if (!REQUEST_FIELDS.includes(key)) throw new Error("field " + key + " is not supported");
  }
  if (request.model !== undefined && request.model !== declaredModel) throw new Error("model must match the selected model");
  if (request.n !== undefined) throw new Error("field n is not supported");
  if (request.video_operation !== undefined && request.video_operation !== "generate") throw new Error("only video_operation generate is supported");
  if (request.resolution !== undefined && request.resolution !== profile.resolution) throw new Error("resolution conflicts with the selected model");
  if (request.size !== undefined) {
    if (typeof request.size !== "string" || !Object.prototype.hasOwnProperty.call(SIZE_RESOLUTIONS, request.size))
      throw new Error("size must be one of " + Object.keys(SIZE_RESOLUTIONS).join(", "));
    if (SIZE_RESOLUTIONS[request.size] !== profile.resolution) throw new Error("size conflicts with the selected model");
  }
  if (typeof request.prompt !== "string" || !request.prompt.trim()) throw new Error("field prompt is required");

  const seconds = request.seconds;
  if (request.duration !== undefined) {
    if (seconds === undefined || request.duration !== seconds) throw new Error("duration must match seconds");
  }
  const automaticSeconds = seconds === -1 && profile.autoSeconds;
  if (!automaticSeconds && (!Number.isInteger(seconds) || seconds < profile.minSeconds || seconds > profile.maxSeconds))
    throw new Error("seconds must be an integer between " + profile.minSeconds + " and " + profile.maxSeconds);

  let aspectRatio = request.aspect_ratio === undefined ? profile.defaultAspect : request.aspect_ratio;
  if (profile.omitAspectRatio) {
    if (request.aspect_ratio !== undefined) throw new Error("aspect_ratio is not supported by this model");
    aspectRatio = undefined;
  } else if (typeof aspectRatio !== "string" || !profile.aspects.includes(aspectRatio)) {
    throw new Error("aspect_ratio must be one of " + profile.aspects.join(", "));
  }

  if (request.images !== undefined && profile.imageField !== "images")
    throw new Error("images is not supported by this model");
  let images;
  if (profile.imageField === "images") {
    if (request.images !== undefined) {
      if (!Array.isArray(request.images) || request.images.length < 1 || request.images.length > profile.maxImages)
        throw new Error("images must contain 1 to " + profile.maxImages + " URLs");
      images = request.images.map((url, index) => ({ url: optionalURL(url, "images[" + index + "]"), role: "reference_image" }));
      if (new Set(images.map((item) => item.url)).size !== images.length) throw new Error("images contains a duplicate URL");
    } else {
      images = roleItems(request.image_with_roles, "image_with_roles", profile.imageRoles, profile.maxImages);
    }
  } else {
    images = roleItems(request.image_with_roles, "image_with_roles", profile.imageRoles, profile.maxImages);
  }
  const videos = roleItems(request.video_with_roles, "video_with_roles", ["reference_video"], profile.maxVideos);
  const audios = roleItems(request.audio_with_roles, "audio_with_roles", ["reference_audio"], profile.maxAudios);
  const firstFrames = images.filter((item) => item.role === "first_frame").length;
  const lastFrames = images.filter((item) => item.role === "last_frame").length;
  const referenceImages = images.filter((item) => item.role === "reference_image").length;
  const frameMode = firstFrames > 0 || lastFrames > 0;
  if (frameMode) {
    if (firstFrames !== 1) throw new Error("image_with_roles must contain exactly one first_frame");
    if (referenceImages > 0) throw new Error("frame pair cannot be combined with reference_image");
    if (profile.framesExclusiveWithVideo && videos.length > 0) throw new Error("frame pair cannot be combined with reference_video");
  }
  if (profile.videoMode === "required" && videos.length === 0) throw new Error("with-video models require at least one reference_video");
  if (profile.videoMode === "forbidden" && videos.length > 0) throw new Error("this model does not accept reference_video");
  if (profile.audioRequiresMedia && audios.length > 0 && images.length === 0 && videos.length === 0)
    throw new Error("audio_with_roles requires image or video material");
  if (profile.adaptiveWithFrames && frameMode && aspectRatio !== "adaptive") throw new Error("frame inputs require aspect_ratio adaptive");
  if (profile.adaptiveWithoutMediaBlocked && aspectRatio === "adaptive" && images.length === 0 && videos.length === 0 && audios.length === 0)
    throw new Error("text-only generation does not support aspect_ratio adaptive");
  if (profile.maxTotalMaterials && images.length + videos.length + audios.length > profile.maxTotalMaterials)
    throw new Error("reference materials must not exceed " + profile.maxTotalMaterials + " items");

  const body = {
    model: declaredModel,
    prompt: request.prompt,
    seconds: seconds,
  };
  if (!profile.omitAspectRatio) body.aspect_ratio = aspectRatio;
  if (request.video_operation !== undefined) body.video_operation = "generate";
  if (request.size !== undefined) body.size = request.size;
  if (profile.imageField === "images") {
    if (images.length > 0) body.images = images.map((item) => item.url);
  } else if (request.image_with_roles !== undefined) {
    body.image_with_roles = images;
  }
  if (request.video_with_roles !== undefined) body.video_with_roles = videos;
  if (request.audio_with_roles !== undefined) body.audio_with_roles = audios;
  return { body: body, profile: profile, videoInput: videos.length > 0 ? "video" : "none" };
}

function normalizeVideoEditRequest(request, declaredModel, profile) {
  const allowed = ["model", "action", "url", "prompt", "resolution", "audio_setting"];
  for (const key of Object.keys(request)) {
    if (!allowed.includes(key)) throw new Error("field " + key + " is not supported");
  }
  if (request.model !== undefined && request.model !== declaredModel) throw new Error("model must match the selected model");
  if (request.action !== undefined && request.action !== "video-edit") throw new Error("action must be video-edit");
  if (typeof request.prompt !== "string" || !request.prompt.trim()) throw new Error("field prompt is required");
  const url = optionalURL(request.url, "url");
  if (request.resolution !== undefined && request.resolution !== "720P") throw new Error("resolution must be 720P");
  if (request.audio_setting !== undefined && request.audio_setting !== "origin") throw new Error("audio_setting must be origin");

  return {
    body: {
      model: declaredModel,
      action: "video-edit",
      url: url,
      prompt: request.prompt,
      resolution: "720P",
      audio_setting: "origin",
    },
    profile: profile,
    videoInput: "video",
  };
}

function normalizeVideoLineSecondRequest(request, declaredModel, profile) {
  const allowed = ["model", "prompt", "seconds", "duration", "resolution", "aspect_ratio", "images", "image_with_roles"];
  for (const key of Object.keys(request)) {
    if (!allowed.includes(key)) throw new Error("field " + key + " is not supported");
  }
  if (request.model !== undefined && request.model !== declaredModel) throw new Error("model must match the selected model");
  if (typeof request.prompt !== "string" || !request.prompt.trim()) throw new Error("field prompt is required");

  const seconds = integerValue(request.seconds);
  if (request.duration !== undefined) {
    const duration = integerValue(request.duration);
    if (seconds === null || duration !== seconds) throw new Error("duration must match seconds");
  }
  if (seconds === null || seconds < profile.minSeconds || seconds > profile.maxSeconds)
    throw new Error("seconds must be an integer between " + profile.minSeconds + " and " + profile.maxSeconds);
  if (profile.fixedSeconds && !profile.fixedSeconds.includes(seconds))
    throw new Error("seconds must be one of " + profile.fixedSeconds.join(", "));

  if (request.resolution !== undefined) {
    if (profile.family !== "minimax") throw new Error("resolution is selected by the model ID");
    if (request.resolution !== profile.resolution) throw new Error("resolution conflicts with the selected model");
  }
  const aspectRatio = request.aspect_ratio === undefined ? profile.defaultAspect : request.aspect_ratio;
  if (typeof aspectRatio !== "string" || !profile.aspects.includes(aspectRatio))
    throw new Error("aspect_ratio must be one of " + profile.aspects.join(", "));

  let images;
  let imageRoles;
  if (request.images !== undefined && request.image_with_roles !== undefined)
    throw new Error("images and image_with_roles cannot be combined");
  if (request.images !== undefined) {
    if (!profile.firstLast) throw new Error("images are supported only by first-last-frame models");
    if (!Array.isArray(request.images) || request.images.length < 1 || request.images.length > 2)
      throw new Error("images must contain 1 or 2 URLs");
    images = request.images.map((url, index) => optionalURL(url, "images[" + index + "]"));
    if (images.length === 2 && images[0] === images[1]) throw new Error("images must not repeat the same URL");
  } else if (request.image_with_roles !== undefined) {
    if (!profile.firstLast) throw new Error("image_with_roles is supported only by first-last-frame models");
    imageRoles = roleItems(request.image_with_roles, "image_with_roles", ["first_frame", "last_frame"], 2);
    images = orderedFrameURLs(imageRoles);
    if (images.length < 1) throw new Error("first-last-frame models require images or image_with_roles");
  } else if (profile.firstLast) {
    throw new Error("first-last-frame models require images");
  }

  const body = {
    model: declaredModel,
    prompt: request.prompt,
    seconds: String(seconds),
    aspect_ratio: aspectRatio,
  };
  if (profile.family === "minimax") body.resolution = profile.resolution;
  if (request.image_with_roles !== undefined) body.image_with_roles = imageRoles;
  else if (images !== undefined) body.images = images;
  return { body: body, profile: profile, videoInput: "none" };
}

function normalizeVideoLineCallRequest(request, declaredModel, profile) {
  const allowed = ["model", "prompt", "size", "aspect_ratio", "images", "image_with_roles"];
  for (const key of Object.keys(request)) {
    if (!allowed.includes(key)) throw new Error("field " + key + " is not supported");
  }
  if (request.model !== undefined && request.model !== declaredModel) throw new Error("model must match the selected model");
  if (typeof request.prompt !== "string" || !request.prompt.trim()) throw new Error("field prompt is required");

  let size;
  if (request.size !== undefined) {
    if (request.size !== "1280x720" && request.size !== "720x1280")
      throw new Error("size must be 1280x720 or 720x1280");
    if (profile.resolution !== "720p") throw new Error("size is supported only by 720p models");
    size = request.size;
  }
  let aspectRatio;
  if (request.aspect_ratio !== undefined) {
    if (profile.resolution !== "720p") throw new Error("aspect_ratio is supported only by 720p models");
    if (typeof request.aspect_ratio !== "string" || !Object.prototype.hasOwnProperty.call(GEMINI_ASPECT_SIZES, request.aspect_ratio))
      throw new Error("aspect_ratio must be 9:16 or 16:9");
    if (size !== undefined && GEMINI_ASPECT_SIZES[request.aspect_ratio] !== size)
      throw new Error("size conflicts with aspect_ratio");
    aspectRatio = request.aspect_ratio;
  }

  let images;
  let imageRoles;
  if (request.images !== undefined && request.image_with_roles !== undefined)
    throw new Error("images and image_with_roles cannot be combined");
  if (request.images !== undefined) {
    if (!profile.firstLast) throw new Error("images are supported only by first-last-frame models");
    if (!Array.isArray(request.images) || request.images.length !== 2)
      throw new Error("images must contain exactly 2 URLs");
    images = request.images.map((url, index) => optionalURL(url, "images[" + index + "]"));
    if (images[0] === images[1]) throw new Error("images must not repeat the same URL");
  } else if (request.image_with_roles !== undefined) {
    if (!profile.firstLast) throw new Error("image_with_roles is supported only by first-last-frame models");
    imageRoles = roleItems(request.image_with_roles, "image_with_roles", ["first_frame", "last_frame"], 2);
    images = orderedFrameURLs(imageRoles);
    if (images.length !== 2) throw new Error("image_with_roles must contain first_frame and last_frame");
  } else if (profile.firstLast) {
    throw new Error("first-last-frame models require images");
  }

  const body = { model: declaredModel, prompt: request.prompt };
  if (size !== undefined) body.size = size;
  if (aspectRatio !== undefined) body.aspect_ratio = aspectRatio;
  if (request.image_with_roles !== undefined) body.image_with_roles = imageRoles;
  else if (images !== undefined) body.images = images;
  return { body: body, profile: profile, videoInput: "none" };
}

function integerValue(value) {
  if (typeof value === "string" && value.trim()) value = Number(value);
  return Number.isInteger(value) ? value : null;
}

function normalizePaiRequest(request, declaredModel, profile) {
  for (const key of Object.keys(request)) {
    if (!REQUEST_FIELDS.includes(key)) throw new Error("field " + key + " is not supported");
  }
  if (request.model !== undefined && request.model !== declaredModel) throw new Error("model must match the selected model");
  if (request.n !== undefined) throw new Error("field n is not supported");
  if (request.images !== undefined) throw new Error("field images is not supported");
  if (request.video_operation !== undefined && request.video_operation !== "generate") throw new Error("only video_operation generate is supported");
  if (request.resolution !== undefined) throw new Error("PAI model resolution is selected by the model ID; resolution must not be sent");
  if (request.size !== undefined) throw new Error("PAI model resolution is selected by the model ID; size must not be sent");
  if (typeof request.prompt !== "string" || !request.prompt.trim()) throw new Error("field prompt is required");

  const seconds = integerValue(request.seconds);
  if (request.duration !== undefined) {
    const duration = integerValue(request.duration);
    if (seconds === null || duration !== seconds) throw new Error("duration must match seconds");
  }
  if (seconds === null || seconds < profile.minSeconds || seconds > profile.maxSeconds)
    throw new Error("seconds must be an integer between " + profile.minSeconds + " and " + profile.maxSeconds);
  if (profile.omitAspectRatio && request.aspect_ratio !== undefined)
    throw new Error("aspect_ratio is not supported by this model");
  if (request.aspect_ratio !== undefined && (typeof request.aspect_ratio !== "string" || !request.aspect_ratio.trim()))
    throw new Error("aspect_ratio must be a non-empty string");
  // The -noref canary alias forbids only reference video; reference images
  // stay available because the upstream candidates accept them.
  if (
    typeof declaredModel === "string" &&
    declaredModel.endsWith("-noref") &&
    Array.isArray(request.video_with_roles) &&
    request.video_with_roles.some((item) => objectValue(item) && item.role === "reference_video")
  )
    throw new Error("model does not accept reference_video");

  const images = roleItems(request.image_with_roles, "image_with_roles", profile.imageRoles || ["first_frame", "last_frame", "reference_image"], profile.maxImages || 0);
  const videos = roleItems(request.video_with_roles, "video_with_roles", ["reference_video"], profile.maxVideos || 0);
  const audios = roleItems(request.audio_with_roles, "audio_with_roles", ["reference_audio"], profile.maxAudios || 0);
  // Seedance and Wan both reject mixing a first/last frame pair with reference
  // image, video, or audio material.
  const frameRole = images.some((item) => item.role === "first_frame" || item.role === "last_frame");
  if (frameRole && images.some((item) => item.role === "reference_image"))
    throw new Error("frame pair cannot be combined with reference_image");
  if (frameRole && videos.length > 0) throw new Error("frame pair cannot be combined with reference_video");
  if (frameRole && audios.length > 0) throw new Error("frame pair cannot be combined with audio_with_roles");

  const body = { model: declaredModel, prompt: request.prompt, seconds: seconds };
  if (request.aspect_ratio !== undefined) body.aspect_ratio = request.aspect_ratio;
  if (request.video_operation !== undefined) body.video_operation = "generate";
  if (request.image_with_roles !== undefined) body.image_with_roles = images;
  if (request.video_with_roles !== undefined) body.video_with_roles = videos;
  if (request.audio_with_roles !== undefined) body.audio_with_roles = audios;
  return { body: body, profile: profile, videoInput: videos.length > 0 ? "video" : "none" };
}

function normalizeBananaRequest(request, declaredModel, profile) {
  for (const key of Object.keys(request)) {
    if (!BANANA_REQUEST_FIELDS.includes(key)) throw new Error("field " + key + " is not supported");
  }
  if (request.model !== undefined && request.model !== declaredModel) throw new Error("model must match the selected model");
  if (typeof request.prompt !== "string" || !request.prompt.trim()) throw new Error("field prompt is required");
  const aspectRatio = request.aspect_ratio === undefined ? "1:1" : request.aspect_ratio;
  if (aspectRatio !== "1:1") throw new Error("aspect_ratio must be 1:1");
  if (request.n !== undefined && request.n !== 1) throw new Error("n must be 1");
  return {
    body: { model: declaredModel, prompt: request.prompt, aspect_ratio: "1:1", n: 1 },
    profile: profile,
  };
}

function normalizeRequest(request, declaredModel, profileModel) {
  if (!objectValue(request)) throw new Error("request body must be an object");
  const profileName = profileModel || declaredModel;
  const profile = modelProfile(profileName);
  if (profile.billing === "banana_image") return normalizeBananaRequest(request, declaredModel, profile);
  if (profile.billing === "pai_call" || profile.billing === "pai_second") return normalizePaiRequest(request, declaredModel, profile);
  if (profile.billing === "video_line_second") return normalizeVideoLineSecondRequest(request, declaredModel, profile);
  if (profile.billing === "video_line_call") return normalizeVideoLineCallRequest(request, declaredModel, profile);
  if (profile.billing === "video_edit") return normalizeVideoEditRequest(request, declaredModel, profile);
  if (profile.billing === "second") return normalizeSecondRequest(request, declaredModel, profile);
  const allowedKeys = new Set(REQUEST_FIELDS);
  for (const key of Object.keys(request)) {
    if (!allowedKeys.has(key)) throw new Error("field " + key + " is not supported");
  }
  if (request.model !== undefined && request.model !== declaredModel) throw new Error("model must match the selected model");
  if (request.n !== undefined) throw new Error("field n is not supported");
  if (request.images !== undefined) throw new Error("field images is not supported");
  if (request.video_operation !== undefined && request.video_operation !== "generate") throw new Error("only video_operation generate is supported");
  if (request.audio_with_roles !== undefined) throw new Error("audio_with_roles is not supported in phase 1");
  if (request.resolution !== undefined && request.resolution !== profile.resolution) throw new Error("resolution conflicts with the selected model");
  if (request.size !== undefined) {
    if (typeof request.size !== "string" || !Object.prototype.hasOwnProperty.call(SIZE_RESOLUTIONS, request.size))
      throw new Error("size must be one of " + Object.keys(SIZE_RESOLUTIONS).join(", "));
    if (SIZE_RESOLUTIONS[request.size] !== profile.resolution) throw new Error("size conflicts with the selected model");
  }
  if (typeof request.prompt !== "string" || !request.prompt.trim()) throw new Error("field prompt is required");

  const seconds = request.seconds;
  if (request.duration !== undefined) {
    if (seconds === undefined || request.duration !== seconds) throw new Error("duration must match seconds");
  }
  if (!Number.isInteger(seconds) || seconds < profile.minSeconds || seconds > profile.maxSeconds)
    throw new Error("seconds must be an integer between " + profile.minSeconds + " and " + profile.maxSeconds);

  const aspectRatio = request.aspect_ratio === undefined ? "16:9" : request.aspect_ratio;
  if (typeof aspectRatio !== "string" || !ASPECT_RATIOS.includes(aspectRatio)) throw new Error("aspect_ratio must be one of " + ASPECT_RATIOS.join(", "));

  const images = roleItems(request.image_with_roles, "image_with_roles", ["first_frame", "last_frame", "reference_image"], profile.maxImages);
  const firstFrames = images.filter((item) => item.role === "first_frame").length;
  const lastFrames = images.filter((item) => item.role === "last_frame").length;
  const referenceImages = images.filter((item) => item.role === "reference_image").length;
  const frameMode = firstFrames > 0 || lastFrames > 0;
  if (frameMode) {
    if (firstFrames !== 1) throw new Error("image_with_roles must contain exactly one first_frame");
    if (referenceImages > 0) throw new Error("frame pair cannot be combined with reference_image");
  }
  const videos = roleItems(request.video_with_roles, "video_with_roles", ["reference_video"], profile.maxVideos);
  if (profile.withVideo && videos.length === 0) throw new Error("with-video models require at least one reference_video");
  if (!profile.withVideo && videos.length > 0) throw new Error("no-video models do not accept reference_video");
  if (frameMode && videos.length > 0) throw new Error("frame pair cannot be combined with reference_video");
  // The supplier manual requires adaptive aspect ratio whenever Seedance 2.5
  // uses a last frame; an explicit ratio would change that mode's contract.
  if (lastFrames > 0 && profileName.startsWith("seedance2.5-") && aspectRatio !== "adaptive")
    throw new Error("seedance2.5 last_frame requires aspect_ratio adaptive");

  const body = {
    model: declaredModel,
    prompt: request.prompt,
    seconds: seconds,
    aspect_ratio: aspectRatio,
  };
  if (request.video_operation !== undefined) body.video_operation = "generate";
  if (request.size !== undefined) body.size = request.size;
  if (request.image_with_roles !== undefined) body.image_with_roles = images;
  if (request.video_with_roles !== undefined) body.video_with_roles = videos;
  return { body: body, profile: profile, videoInput: videos.length > 0 ? "video" : "none" };
}

function statusResult(body) {
  const data = unwrapData(body);
  if (!data || typeof data.status !== "string" || !data.status.trim()) return { data: data, status: "UNKNOWN" };
  const status = data.status.trim().toLowerCase();
  const statuses = {
    queued: "QUEUED",
    in_progress: "IN_PROGRESS",
    completed: "SUCCESS",
    failed: "FAILURE",
    cancelled: "FAILURE",
    canceled: "FAILURE",
    expired: "FAILURE",
    timed_out: "FAILURE",
    timeout: "FAILURE",
  };
  return { data: data, status: statuses[status] || "UNKNOWN", rawStatus: status };
}

function validTotalTokens(body) {
  const data = unwrapData(body);
  const usage = data && data.usage;
  const tokens = usage && usage.total_tokens;
  return typeof tokens === "number" && Number.isFinite(tokens) && tokens > 0 ? tokens : null;
}

function validSeconds(value, allowZero) {
  return typeof value === "number" && Number.isFinite(value) && (allowZero ? value >= 0 : value > 0) ? value : null;
}

function taskIdFrom(body) {
  const data = unwrapData(body);
  const taskId = data && (data.id !== undefined ? data.id : data.task_id);
  if (typeof taskId !== "string" || !taskId.trim()) throw new Error("upstream task id is missing or invalid");
  return taskId;
}

function videoURL(ctx, taskId, suffix) {
  if (typeof ctx.baseUrl !== "string" || !ctx.baseUrl) throw new Error("upstream base URL is required");
  return ctx.baseUrl + "/v1/videos/" + encodeURIComponent(taskId) + (suffix || "");
}

// The public request stays in the gateway's canonical shape so host-side
// reference video measurement can read video_with_roles from task_request.
// Each upstream family is translated here, immediately before submission.
function translateRequestBody(profile, publicBody, upstreamModel) {
  if (profile.family === "wan") return translateWanBody(publicBody, upstreamModel);
  if (profile.family === "happyhorse" && profile.billing !== "video_edit")
    return translateHappyHorseBody(publicBody, upstreamModel);
  if (profile.family === "grok") return translateGrokBody(publicBody, upstreamModel);
  if (profile.billing === "video_line_call" && profile.family === "omni")
    return translateGeminiBody(publicBody, upstreamModel);
  if (profile.billing === "video_line_second" && profile.family === "minimax" && publicBody.image_with_roles !== undefined) {
    const body = Object.assign({}, publicBody, { model: upstreamModel });
    body.images = orderedFrameURLs(body.image_with_roles);
    delete body.image_with_roles;
    return body;
  }
  return Object.assign({}, publicBody, { model: upstreamModel });
}

function translateWanBody(publicBody, upstreamModel) {
  const body = { model: upstreamModel, prompt: publicBody.prompt, seconds: publicBody.seconds };
  if (publicBody.aspect_ratio !== undefined) body.aspect_ratio = publicBody.aspect_ratio;
  if (publicBody.video_operation !== undefined) body.video_operation = publicBody.video_operation;
  const images = publicBody.image_with_roles || [];
  const frames = images.filter((item) => item.role === "first_frame" || item.role === "last_frame");
  const referenceImages = images.filter((item) => item.role === "reference_image").map((item) => item.url);
  if (frames.length > 0) body.image_with_roles = frames;
  else if (referenceImages.length > 0) body.reference_images = referenceImages;
  const videos = publicBody.video_with_roles || [];
  if (videos.length > 0) body.video_list = videos.map((item) => ({ video_url: item.url }));
  const audios = publicBody.audio_with_roles || [];
  if (audios.length > 0) body.audio_with_roles = audios;
  return body;
}

function translateHappyHorseBody(publicBody, upstreamModel) {
  const images = publicBody.image_with_roles || [];
  const firstFrames = images.filter((item) => item.role === "first_frame");
  const referenceImages = images.filter((item) => item.role === "reference_image").map((item) => item.url);
  const body = { model: upstreamModel, prompt: publicBody.prompt, seconds: publicBody.seconds };
  if (publicBody.aspect_ratio !== undefined) body.aspect_ratio = publicBody.aspect_ratio;
  if (publicBody.video_operation !== undefined) body.video_operation = publicBody.video_operation;
  if (referenceImages.length > 0) {
    body.action = "reference-to-video";
    body.reference_images = referenceImages;
  } else if (firstFrames.length > 0) {
    body.action = "image-to-video";
    body.image_urls = [firstFrames[0].url];
  } else {
    body.action = "text-to-video";
  }
  return body;
}

function translateGrokBody(publicBody, upstreamModel) {
  const images = publicBody.image_with_roles || [];
  const firstFrames = images.filter((item) => item.role === "first_frame");
  const referenceImages = images.filter((item) => item.role === "reference_image").map((item) => item.url);
  const body = { model: upstreamModel, prompt: publicBody.prompt, seconds: publicBody.seconds };
  if (publicBody.aspect_ratio !== undefined) body.aspect_ratio = publicBody.aspect_ratio;
  if (publicBody.video_operation !== undefined) body.video_operation = publicBody.video_operation;
  if (referenceImages.length > 0) {
    body.video_generation_mode = "reference_images_to_video";
    body.reference_images = referenceImages;
  } else if (firstFrames.length > 0) {
    body.video_generation_mode = "first_frame_image_to_video";
    body.image = firstFrames[0].url;
  } else {
    body.video_generation_mode = "text_to_video";
  }
  return body;
}

function translateGeminiBody(publicBody, upstreamModel) {
  const body = { model: upstreamModel, prompt: publicBody.prompt };
  if (publicBody.image_with_roles !== undefined) body.images = orderedFrameURLs(publicBody.image_with_roles);
  else if (publicBody.images !== undefined) body.images = publicBody.images;
  if (publicBody.size !== undefined) body.size = publicBody.size;
  else if (publicBody.aspect_ratio !== undefined) body.size = GEMINI_ASPECT_SIZES[publicBody.aspect_ratio];
  return body;
}

export function buildSubmitRequest(ctx) {
  const upstreamModel = ctx.upstreamModel || ctx.model;
  const normalized = normalizeRequest(ctx.requestBody, ctx.model, profileModelFor(ctx.model, upstreamModel));
  const body = translateRequestBody(normalized.profile, normalized.body, upstreamModel);
  // The supplier's New API path parses the OpenAI video request DTO, where
  // seconds is a string; PAI records also use that wire shape.
  if (normalized.profile.billing === "pai_call" || normalized.profile.billing === "pai_second") {
    body.seconds = String(body.seconds);
    body.duration = normalized.body.seconds;
  }
  return {
    url: ctx.baseUrl + "/v1/videos",
    method: "POST",
    headers: { Authorization: "Bearer " + ctx.apiKey, "Content-Type": "application/json" },
    body: body,
  };
}

export function parseSubmitResponse(_ctx, response) {
  const body = response && response.body;
  const data = unwrapData(body);
  if (!data) throw new Error("invalid video submission response");
  const taskId = taskIdFrom(body);
  const parsedStatus = statusResult(body);
  if (parsedStatus.status === "UNKNOWN" && parsedStatus.rawStatus) throw new Error("unrecognized task status: " + parsedStatus.rawStatus);
  const result = { taskId: taskId, taskData: body };
  const model = _ctx && (_ctx.upstreamModel || _ctx.model);
  // Remember whether the request carried a reference video: the completion
  // expression needs it to choose between the text-only and reference tiers.
  const state = {};
  const queuedRoles = _ctx && _ctx.requestBody && _ctx.requestBody.video_with_roles;
  if (Array.isArray(queuedRoles)) state.has_reference_video = queuedRoles.length > 0;
  if (isVideoLineSecondModel(model) && _ctx && _ctx.requestBody && _ctx.requestBody.seconds !== undefined) {
    const seconds = Number(_ctx.requestBody.seconds);
    if (Number.isFinite(seconds) && seconds > 0) state.seconds = seconds;
  }
  if (Object.keys(state).length > 0) result.state = state;
  if (parsedStatus.status === "SUCCESS") {
    const immediate = { status: "SUCCESS", progress: "100%" };
    const tokens = validTotalTokens(body);
    if (tokens !== null) immediate.totalTokens = tokens;
    result.immediate = immediate;
  } else if (parsedStatus.status === "FAILURE") {
    const error = parsedStatus.data.error;
    result.immediate = {
      status: "FAILURE",
      progress: "100%",
      reason: error && typeof error.message === "string" ? error.message : "video generation failed",
    };
  }
  return result;
}

export function extractUsage(ctx) {
  const upstreamModel = ctx.upstreamModel || ctx.model;
  const normalized = normalizeRequest(ctx.requestBody, ctx.model, profileModelFor(ctx.model, upstreamModel));
  // The supplier's Max Plan and Kling prices branch on whether a reference video
  // was supplied, so every video family reports that fact from the request.
  const hasReferenceVideo = normalized.videoInput === "video";
  if (normalized.profile.billing === "banana_image") {
    return { image_count: 1 };
  }
  if (normalized.profile.billing === "pai_call") {
    return { has_reference_video: hasReferenceVideo };
  }
  if (normalized.profile.billing === "pai_second") {
    if (ctx.usagePurpose === "billing_ratios") {
      return { seconds: normalized.body.seconds };
    }
    // The supplier does not report output/input seconds for the Flash
    // per-second models, so a reference request cannot settle on measured
    // reference time. Reserve the requested generation seconds as the
    // reference estimate; completion usage, when present, replaces it.
    const referenceSeconds = normalized.videoInput === "video" ? normalized.body.seconds : 0;
    return {
      seconds: normalized.body.seconds,
      reference_seconds: referenceSeconds,
      output_seconds: normalized.body.seconds,
      input_seconds: referenceSeconds,
      has_reference_video: hasReferenceVideo,
    };
  }
  if (normalized.profile.billing === "video_line_second") {
    return { seconds: Number(normalized.body.seconds) };
  }
  if (normalized.profile.billing === "video_line_call") {
    return {};
  }
  if (normalized.profile.billing === "video_edit" || normalized.profile.billing === "second") {
    return { output_seconds: 0, input_seconds: 0, has_reference_video: hasReferenceVideo };
  }
  return {
    tokens: 0,
    resolution: normalized.profile.resolution,
    video_input: normalized.videoInput,
  };
}

export function buildQueryRequest(ctx) {
  if (typeof ctx.taskId !== "string" || !ctx.taskId.trim()) throw new Error("upstream task id is required");
  return { url: videoURL(ctx, ctx.taskId), method: "GET", headers: { Authorization: "Bearer " + ctx.apiKey } };
}

export function parseTaskResult(_ctx, body) {
  const parsed = statusResult(body);
  const result = { status: parsed.status };
  if (parsed.status === "UNKNOWN") {
    result.reason = "unrecognized task status: " + String(parsed.rawStatus || "missing");
    return result;
  }
  if (parsed.status === "SUCCESS") {
    result.progress = "100%";
    const tokens = validTotalTokens(body);
    if (tokens !== null) result.totalTokens = tokens;
    return result;
  }
  if (parsed.status === "FAILURE") {
    const error = parsed.data && parsed.data.error;
    const fallbackReason =
      parsed.rawStatus && parsed.rawStatus !== "failed"
        ? "video generation " + parsed.rawStatus
        : "video generation failed";
    result.reason = error && typeof error.message === "string" && error.message ? error.message : fallbackReason;
    return result;
  }
  const progress = parsed.data && parsed.data.progress;
  if (typeof progress === "number" && Number.isFinite(progress) && progress >= 0 && progress <= 100) result.progress = progress + "%";
  return result;
}

export function extractUsageOnComplete(ctx, taskResult, body) {
  if (!taskResult || taskResult.status !== "SUCCESS") return {};
  const data = unwrapData(body);
  const context = ctx || {};
  if (
    isBananaModel(context.upstreamModel) ||
    isBananaModel(context.model) ||
    isBananaModel(body && body.model) ||
    isBananaModel(data && data.model)
  ) {
    return { image_count: 1 };
  }
  const model = context.upstreamModel || context.model;
  const stateReferenceVideo =
    context.state && typeof context.state.has_reference_video === "boolean"
      ? context.state.has_reference_video
      : null;
  if (isVideoLineSecondModel(model)) {
    const usage = data && data.usage;
    const usageSeconds = usage && validSeconds(usage.seconds, false);
    if (usageSeconds !== null) return { seconds: usageSeconds };
    const stateSeconds = context.state && validSeconds(context.state.seconds, false);
    if (stateSeconds !== null) return { seconds: stateSeconds };
    console.log("warning: completed video-line response has no usable seconds; actual billing facts were not reported");
    return {};
  }
  if (isVideoLineCallModel(model)) {
    return {};
  }
  const usage = data && data.usage;
  if (!objectValue(usage)) {
    console.log("warning: completed video response has no usable usage; actual billing facts were not reported");
    return stateReferenceVideo === null ? {} : { has_reference_video: stateReferenceVideo };
  }
  const paiSecond = isPaiSecondModel(model);
  const outputSeconds = validSeconds(usage.output_seconds, false);
  if (outputSeconds !== null) {
    const facts = { output_seconds: outputSeconds };
    const inputSeconds = validSeconds(usage.input_seconds, true);
    if (inputSeconds !== null) {
      facts.input_seconds = inputSeconds;
    } else {
      console.log("warning: completed per-second video response has no valid usage.input_seconds; input video time was not reported");
    }
    if (paiSecond) {
      facts.seconds = outputSeconds;
    }
    // A PAI per-call expression can still branch on reference_seconds, so the
    // reference fact is published for both PAI pricing families. The TA per-
    // second family only bills input_seconds and keeps its older shape.
    if ((paiSecond || isPaiCallModel(model)) && inputSeconds !== null) facts.reference_seconds = inputSeconds;
    if (stateReferenceVideo !== null) facts.has_reference_video = stateReferenceVideo;
    return facts;
  }
  if (paiSecond) {
    const usageSeconds = validSeconds(usage.seconds, false);
    if (usageSeconds !== null) {
      const facts = { seconds: usageSeconds, output_seconds: usageSeconds };
      const referenceSeconds = validSeconds(usage.reference_seconds, true);
      if (referenceSeconds !== null) {
        facts.reference_seconds = referenceSeconds;
        facts.input_seconds = referenceSeconds;
      } else {
        console.log("warning: completed per-second video response has no valid usage.reference_seconds; reference video time was not reported");
      }
      return facts;
    }
  }
  const tokens = validTotalTokens(body);
  if (tokens === null) {
    console.log("warning: completed video response has no valid usage; actual billing facts were not reported");
    return {};
  }
  return { tokens: tokens, totalTokens: tokens };
}

function isImageData(data) {
  if (!objectValue(data)) return false;
  if (data.media_type === "image" || typeof data.image_url === "string") return true;
  if (typeof data.url !== "string") return false;
  return data.url.split(/[?#]/, 1)[0].endsWith("/artifacts/image/content");
}

export function listArtifacts(task) {
  if (!task || task.status !== "SUCCESS") return [];
  return isImageData(unwrapData(task.data)) ? [{ key: "image", type: "image" }] : [{ key: "video", type: "video" }];
}

// Compares the scheme, host, and non-default port of two absolute HTTP(S)
// URLs so the supplier bearer is only sent back to the configured supplier
// origin.
function urlHostKey(value) {
  const match = /^(https?):\/\/([^/?#]*)/i.exec(value);
  if (!match) return null;
  const scheme = match[1].toLowerCase();
  let authority = match[2];
  const at = authority.lastIndexOf("@");
  if (at >= 0) authority = authority.slice(at + 1);
  let hostname = authority;
  let port = "";
  if (authority.startsWith("[")) {
    const end = authority.indexOf("]");
    if (end < 0) return null;
    hostname = authority.slice(0, end + 1);
    if (end + 1 < authority.length) {
      if (authority[end + 1] !== ":") return null;
      port = authority.slice(end + 2);
    }
  } else {
    const colon = authority.lastIndexOf(":");
    if (colon >= 0) {
      hostname = authority.slice(0, colon);
      port = authority.slice(colon + 1);
    }
  }
  if (!hostname) return null;
  if (port === (scheme === "https" ? "443" : "80")) port = "";
  return scheme + "://" + hostname.toLowerCase() + (port ? ":" + port : "");
}

export function buildContentRequest(ctx) {
  if (ctx.artifactKey === "image") {
    if (ctx.clientRequest.method !== "GET" && ctx.clientRequest.method !== "HEAD") throw new Error("image content supports GET and HEAD only");
    const data = unwrapData(ctx.data) || {};
    const imageUrl = data.image_url || data.url;
    if (typeof imageUrl !== "string" || !/^https?:\/\/[^\s/?#]+(?:[/?#][^\s]*)?$/i.test(imageUrl))
      throw new Error("image artifact URL is invalid");
    const imageHost = urlHostKey(imageUrl);
    if (!imageHost || imageHost !== urlHostKey(typeof ctx.baseUrl === "string" ? ctx.baseUrl : ""))
      throw new Error("image artifact URL host does not match the supplier host");
    return { url: imageUrl, method: ctx.clientRequest.method, headers: { Authorization: "Bearer " + ctx.apiKey } };
  }
  if (ctx.artifactKey !== "video") throw new Error("artifact_not_found");
  if (ctx.clientRequest.method !== "GET" && ctx.clientRequest.method !== "HEAD") throw new Error("video content supports GET and HEAD only");
  if (typeof ctx.upstreamTaskId !== "string" || !ctx.upstreamTaskId.trim()) throw new Error("upstream task id is required");
  const data = unwrapData(ctx.data) || {};
  const resultUrl = data.video_url || data.url || data.result_url;
  if (typeof resultUrl === "string" && resultUrl.trim() === resultUrl && /^https?:\/\/[^\s/?#]+(?:[/?#][^\s]*)?$/i.test(resultUrl)) {
    // PAI's CDN rejects non-browser clients, and the result URL is already
    // public/signed. Do not send the supplier API key to a foreign origin.
    return { url: resultUrl, method: ctx.clientRequest.method, headers: { "User-Agent": CONTENT_USER_AGENT } };
  }
  return {
    url: videoURL(ctx, ctx.upstreamTaskId, "/content"),
    method: ctx.clientRequest.method,
    headers: { Authorization: "Bearer " + ctx.apiKey },
  };
}

export const protocols = {
  openai_video: {
    decodeRequest(ctx) {
      if (!ctx.body || ctx.body.kind !== "json") throw new Error("JSON body required");
      const declaredModel = ctx.model;
      const normalized = normalizeRequest(ctx.body.value, declaredModel, profileModelFor(declaredModel, ctx.upstreamModel || declaredModel));
      const hasMedia = normalized.body.image_with_roles || normalized.body.video_with_roles || normalized.body.audio_with_roles;
      const action =
        normalized.profile.billing === "banana_image" ? "text_to_image" : hasMedia ? "image_to_video" : "text_to_video";
      return {
        kind: "submit",
        model: declaredModel,
        action: action,
        requestBody: normalized.body,
      };
    },
    render(_ctx, task) {
      const data = unwrapData(task.data) || {};
      const statuses = {
        NOT_START: "queued",
        SUBMITTED: "queued",
        QUEUED: "queued",
        IN_PROGRESS: "in_progress",
        SUCCESS: "completed",
        FAILURE: "failed",
      };
      const output = {
        id: task.task_id,
        object: "video",
        model: task.properties ? task.properties.origin_model_name || "" : "",
        status: statuses[task.status] || "unknown",
        progress: Number(String(task.progress || "0").replace("%", "")),
        created_at: Number(task.created_at || 0),
      };
      // Nano Banana tasks are reported through the same OpenAI video object,
      // but the deliverable is one image. Publish only a gateway-relative
      // artifact address; the upstream image URL and task id stay private.
      const isImage = isImageData(data);
      if (isImage) output.media_type = "image";
      if (task.status === "SUCCESS" && isImage) {
        const imagePath = "/v1/tasks/" + encodeURIComponent(task.task_id) + "/artifacts/image/content";
        output.image_url = imagePath;
        output.url = imagePath;
      }
      if (task.status === "FAILURE") {
        output.error = {
          code: "video_generation_failed",
          message: typeof task.fail_reason === "string" && task.fail_reason ? task.fail_reason : "video generation failed",
        };
      }
      // The public representation must never expose the supplier's raw task
      // object: it can carry the private upstream task id and signed media URLs.
      // Only the measured billing facts are safe to publish.
      const usage = data.usage;
      if (objectValue(usage)) {
        const publicUsage = {};
        const total = usage.total_tokens;
        const outputSeconds = usage.output_seconds;
        const inputSeconds = usage.input_seconds;
        if (typeof total === "number" && Number.isFinite(total) && total >= 0) publicUsage.total_tokens = total;
        if (validSeconds(outputSeconds, true) !== null) publicUsage.output_seconds = outputSeconds;
        if (validSeconds(inputSeconds, true) !== null) publicUsage.input_seconds = inputSeconds;
        if (Object.keys(publicUsage).length > 0) output.usage = publicUsage;
      }
      return output;
    },
  },
};
