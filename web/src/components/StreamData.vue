<!-- eslint-disable vue/no-v-html -->
<template>
  <div v-if="viewmode === 'cards'">
    <!--
      Streams can have more than 100k chunks, so avoid components in here. Every
      component costs multiple times more than the plain elements it renders.
    -->
    <div
      v-for="(chunk, index) in renderedChunks"
      :key="index"
      v-memo="[presentations[index], titleClass, highlightMatches, urlDecode]"
    >
      <div
        :class="[
          titleClass,
          'v-row v-row--no-gutters text-caption align-center',
        ]"
      >
        <div class="v-col v-col-1 ml-4">
          <i
            v-if="chunk.Direction === 0"
            class="mdi mdi-arrow-right-thin-circle-outline chunk-direction text-red"
            aria-hidden="true"
          ></i>
          <i
            v-else
            class="mdi mdi-arrow-left-thin-circle-outline chunk-direction text-green"
            aria-hidden="true"
          ></i>
          {{ chunk.Direction === 0 ? "Client" : "Server" }}
        </div>
        <div
          v-if="chunk.Time !== undefined"
          class="v-col v-col-1"
          :title="formatDate(chunk.Time)"
        >
          +{{ formatDateDifference(chunk.Time, data[index - 1]?.Time) }}
        </div>
        <div class="v-col v-col-1">
          {{ formatChunkSize(chunk) }}
        </div>
        <div class="v-col">
          <template v-for="p in chunkPresentations" :key="p.value">
            <button
              v-if="p.value !== 'web' || supportsIframeVisualization(chunk)"
              type="button"
              :class="[
                'mdi chunk-button',
                p.icon,
                { 'chunk-button--active': presentations[index] === p.value },
              ]"
              :title="p.title"
              :aria-label="p.title"
              :aria-pressed="presentations[index] === p.value"
              @click="presentations[index] = p.value"
            ></button>
          </template>
        </div>
        <div class="v-col v-col-2">
          <button
            type="button"
            class="mdi mdi-chef-hat chunk-button"
            title="Open in CyberChef"
            aria-label="Open in CyberChef"
            @click="openInCyberChef(chunk)"
          ></button>
          <button
            type="button"
            class="mdi mdi-download chunk-button"
            title="Download"
            aria-label="Download"
            @click="downloadChunk(index, chunk)"
          ></button>
          <button
            type="button"
            class="mdi mdi-content-copy chunk-button"
            title="Copy Content"
            aria-label="Copy Content"
            @click="copyToClipboard(chunk, presentations[index])"
          ></button>
        </div>
      </div>
      <div class="break-all ma-4 mt-2">
        <span
          v-if="presentations[index] === 'ascii'"
          class="chunk"
          :data-chunk-idx="index"
          :class="[classes(chunk)]"
          v-html="inlineAscii(chunk)"
        >
        </span>
        <span
          v-else-if="presentations[index] === 'utf-8'"
          class="chunk"
          :data-chunk-idx="index"
          :class="[classes(chunk)]"
          v-html="inlineUnicode(chunk)"
        >
        </span>
        <pre
          v-else-if="presentations[index] === 'hexdump'"
          :class="[classes(chunk), 'hexdump']"
          >{{ hexdump(chunk.Content) }}</pre>

        <span
          v-else-if="presentations[index] === 'raw'"
          :class="[classes(chunk)]"
          >{{ inlineHex(chunk.Content) }}<br
        /></span>
        <template v-else-if="presentations[index] === 'web'">
          <div v-if="supportsIframeVisualization(chunk)" class="iframe-content">
            <iframe
              :src="`data:${chunk.ContentType};base64,${chunk.Content}`"
              width="100%"
              height="100%"
              sandbox=""
              csp="default-src 'none'"
            ></iframe>
          </div>
          <span v-else>
            <span class="text-caption">Unsupported content type: </span>
            <span class="text-body-2">{{ chunk.ContentType }}</span>
          </span>
        </template>
      </div>
    </div>
  </div>
  <div v-else>
    <v-card>
      <v-card-text>
        <template v-if="presentation === 'ascii'">
          <span
            v-for="(chunk, index) in data"
            :key="index"
            class="chunk"
            :data-chunk-idx="index"
            :class="[classes(chunk)]"
            v-html="inlineAscii(chunk)"
          >
          </span>
        </template>
        <template v-else-if="presentation === 'utf-8'">
          <span
            v-for="(chunk, index) in data"
            :key="index"
            class="chunk"
            :data-chunk-idx="index"
            :class="[classes(chunk)]"
            v-html="inlineUnicode(chunk)"
          >
          </span>
        </template>
        <template v-else-if="presentation === 'hexdump'">
          <pre
            v-for="(chunk, index) in data"
            :key="index"
            :class="[classes(chunk), 'hexdump']"
            >{{ hexdump(chunk.Content) }}</pre>
        </template>
        <template v-else>
          <span
            v-for="(chunk, index) in data"
            :key="index"
            :class="[classes(chunk)]"
            >{{ inlineHex(chunk.Content) }}<br
          /></span>
        </template>
      </v-card-text>
    </v-card>
  </div>
</template>

<script lang="ts" setup>
import { Data, DataRegexes } from "@/apiClient";
import {
  PropType,
  computed,
  onBeforeUnmount,
  onMounted,
  ref,
  toRaw,
  watch,
} from "vue";
import { formatDate } from "@/filters";
import {
  escapeRegex,
  handleUnicodeDecode,
  tryURLDecodeIfEnabled,
} from "@/lib/utils";
import moment from "moment";
import prettyBytes from "pretty-bytes";
import { getColorScheme, onColorSchemeChange } from "@/lib/darkmode";
import { useStreamStore } from "@/stores/stream";
import { EventBus } from "./EventBus";
import { CYBERCHEF_URL } from "@/lib/constants";

const stream = useStreamStore();
const props = defineProps({
  viewmode: {
    type: String,
    required: true,
  },
  presentation: {
    type: String,
    required: true,
  },
  data: {
    type: Array as PropType<Data[]>,
    required: true,
  },
  highlightMatches: {
    type: Object as PropType<DataRegexes>,
    required: false,
    default: () => ({ Client: null, Server: null }),
  },
  urlDecode: {
    type: Boolean,
    required: false,
    default: false,
  },
});

const formatDateDifference = (first: string, second: string | undefined) => {
  if (second === undefined) return "0 ms";
  if (first === second) return "0 ms";
  const ms = moment(first).diff(moment(second));
  if (ms < 1000) return `${ms} ms`;
  const seconds = ms / 1000;
  if (seconds < 60) {
    return `${seconds} s`;
  }
  const minutes = Math.floor(seconds / 60);
  return `${minutes}:${seconds} s`;
};

const formatChunkSize = (chunk: Data) => {
  const size = atob(chunk.Content).length;
  return prettyBytes(size, {
    maximumFractionDigits: 1,
    binary: true,
  });
};

const chunkPresentations = [
  { value: "ascii", title: "ASCII", icon: "mdi-text-long" },
  { value: "utf-8", title: "UTF-8", icon: "mdi-format-font" },
  { value: "hexdump", title: "HEXDUMP", icon: "mdi-format-columns" },
  { value: "raw", title: "RAW", icon: "mdi-hexadecimal" },
  { value: "web", title: "WEB", icon: "mdi-web" },
];

// the chunks are never modified, avoid the overhead of making them reactive
const data = toRaw(props.data).map((chunk) => toRaw(chunk));
const presentations = ref<string[]>([]);

// Add the chunks in batches to show the beginning of long streams immediately
// and to keep the page usable while the remaining chunks are added.
const CHUNKS_PER_BATCH = 500;
const renderedCount = ref(CHUNKS_PER_BATCH);
const renderedChunks = computed(() => data.slice(0, renderedCount.value));
let renderTimer: number | undefined;
const renderNextBatch = () => {
  if (props.viewmode !== "cards" || renderedCount.value >= data.length) return;
  renderedCount.value += CHUNKS_PER_BATCH;
  renderTimer = window.setTimeout(renderNextBatch);
};
onMounted(() => {
  renderTimer = window.setTimeout(renderNextBatch);
});
onBeforeUnmount(() => window.clearTimeout(renderTimer));

const getBgThemeColor = () =>
  getColorScheme() === "dark" ? "bg-grey-darken-3" : "bg-grey-lighten-3";
const titleClass = ref(getBgThemeColor());
onColorSchemeChange(() => {
  titleClass.value = getBgThemeColor();
});

watch(
  () => props.presentation,
  (newPresentation) => {
    presentations.value = data.map(() => newPresentation);
  },
  { immediate: true },
);

const highlightRegex = (highlight: string[] | null) =>
  highlight?.map((regex) => {
    try {
      if (regex === "") return undefined;
      // replace \x{XX} with the actual character
      regex = regex.replace(/\\x{([0-9a-fA-F]{2})}/g, (_, hex) => {
        const decoded = String.fromCharCode(parseInt(hex as string, 16));
        if (escapeRegex.test(decoded)) return `\\${decoded}`;
        return decoded;
      });
      return new RegExp(regex, "g");
    } catch {
      console.error(`Invalid regex: ${regex}`);
    }
  });

const highlightMatchesClient = computed(() =>
  highlightRegex(props.highlightMatches.Client),
);
const highlightMatchesServer = computed(() =>
  highlightRegex(props.highlightMatches.Server),
);

const asciiMap = Array.from({ length: 0x100 }, (_, i) => {
  if (i != 0x0d && i != 0x0a && (i < 0x20 || i > 0x7e)) return ".";
  return `&#x${i.toString(16).padStart(2, "0")};`;
});

const handleHighlightMatches = (
  direction: number,
  chunkData: string,
  asciiEscaped: string[],
) => {
  const highlightMatchesRegex =
    direction === 0
      ? highlightMatchesClient.value
      : highlightMatchesServer.value;
  if (highlightMatchesRegex !== undefined) {
    const highlights: number[][] = [];
    for (const regex of highlightMatchesRegex) {
      if (regex === undefined) continue;
      for (const match of chunkData.matchAll(regex)) {
        highlights.push([match.index, match[0].length]);
      }
    }
    highlights.sort((a, b) => a[0] - b[0] || a[1] - b[1]);
    let highlightIndex = 0;
    for (const [index, length] of highlights) {
      asciiEscaped[index] =
        `<span class="mark" data-offset="${index}">${asciiEscaped[index]}`;
      if (highlightIndex > 0) {
        asciiEscaped[index] = `</span>${asciiEscaped[index]}`;
      }
      asciiEscaped[index + length - 1] =
        `${asciiEscaped[index + length - 1]}</span><span data-offset="${index + length}">`;
      highlightIndex++;
    }
    if (highlightIndex > 0) {
      asciiEscaped[asciiEscaped.length - 1] =
        `${asciiEscaped[asciiEscaped.length - 1]}</span>`;
    }
  }

  return asciiEscaped.join("");
};

const inlineUnicode = (chunk: Data) => {
  const chunkData = handleUnicodeDecode(chunk, props.urlDecode);
  const asciiEscaped = chunkData.split("").map((c) => {
    const charCode = c.charCodeAt(0);
    return asciiMap[charCode] !== undefined ? asciiMap[charCode] : c;
  });
  return handleHighlightMatches(chunk.Direction, chunkData, asciiEscaped);
};

const inlineAscii = (chunk: Data) => {
  const chunkData = tryURLDecodeIfEnabled(atob(chunk.Content), props.urlDecode);
  const asciiEscaped = chunkData
    .split("")
    .map((c) => asciiMap[c.charCodeAt(0)]);
  return handleHighlightMatches(chunk.Direction, chunkData, asciiEscaped);
};

const classes = (chunk: Data) => ({
  chunk: true,
  client: chunk.Direction === 0,
  server: chunk.Direction === 1,
});

const inlineHex = (b64: string) => {
  const ui8 = Uint8Array.from(
    atob(b64)
      .split("")
      .map((char) => char.charCodeAt(0)),
  );
  const str = ([] as number[]).slice
    .call(ui8)
    .map((i) => i.toString(16).padStart(2, "0"))
    .join("");
  return str;
};

const hexdump = (b64: string) => {
  const ui8 = Uint8Array.from(
    atob(b64)
      .split("")
      .map((char) => char.charCodeAt(0)),
  );
  const str = ([] as number[]).slice
    .call(ui8)
    .map((i) => i.toString(16).padStart(2, "0"))
    .join("")
    .match(/.{1,2}/g)
    ?.join(" ")
    .match(/.{1,48}/g)
    ?.map(function (str) {
      while (str.length < 48) {
        str += " ";
      }
      let ascii =
        str
          .replace(/ /g, "")
          .match(/.{1,2}/g)
          ?.map(function (ch) {
            let c = String.fromCharCode(parseInt(ch, 16));
            if (!/[ -~]/.test(c)) {
              c = ".";
            }
            return c;
          })
          .join("") ?? "";
      while (ascii.length < 16) {
        ascii += " ";
      }
      return str + " |" + ascii + "|";
    })
    .join("\n");
  return str;
};

const validateMediaTypeWithCharsetParameter = (
  chunk: Data,
  mediaType: string,
) => {
  if (!chunk.ContentType?.toLowerCase().startsWith(mediaType)) return false;
  const params = chunk.ContentType.split(";");
  if (params.length > 2) return false;
  for (let i = 1; i < params.length; i++) {
    const param = params[i].trim().toLowerCase();
    if (!param.startsWith("charset=")) return false;
    const charset = param.substring("charset=".length);
    if (!/^[a-zA-Z0-9\-+./]+$/.test(charset)) return false;
  }
  return true;
};

const isHTMLMediaType = (chunk: Data) => {
  // text/html;charset=UTF-8
  return validateMediaTypeWithCharsetParameter(chunk, "text/html");
};

const isImageMediaType = (chunk: Data) => {
  // https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/MIME_types#image_types
  // https://www.iana.org/assignments/media-types/media-types.xhtml#image
  return [
    "image/apng",
    "image/avif",
    "image/gif",
    "image/jpeg",
    "image/png",
    "image/svg+xml",
    "image/webp",
    "image/x-icon",
    "image/bmp",
  ].includes(chunk.ContentType?.toLowerCase() ?? "");
};

const supportsIframeVisualization = (chunk: Data) => {
  return isHTMLMediaType(chunk) || isImageMediaType(chunk);
};
const downloadChunk = (index: number, chunk: Data) => {
  const blob = new Blob([atob(chunk.Content)], {
    type: "application/octet-stream",
  });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = `chunk-${stream.id}-${index}.bin`;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  URL.revokeObjectURL(url);
};

const copyToClipboard = (chunk: Data, presentation: string) => {
  let content;
  switch (presentation) {
    case "ascii":
      content = tryURLDecodeIfEnabled(atob(chunk.Content), props.urlDecode);
      break;
    case "utf-8":
      content = handleUnicodeDecode(chunk, props.urlDecode);
      break;
    case "hexdump":
      content = hexdump(chunk.Content) ?? "";
      break;
    case "raw":
      content = inlineHex(chunk.Content);
      break;
    default:
      EventBus.emit(
        "showError",
        `Unknown presentation format: ${presentation}`,
      );
      return;
  }
  navigator.clipboard
    .writeText(content)
    .then(() => {
      EventBus.emit("showMessage", "Copied content to clipboard.");
    })
    .catch((err) => {
      EventBus.emit("showError", `Failed to copy to clipboard: ${err}`);
    });
};

function openInCyberChef(chunk: Data) {
  window.open(
    `${CYBERCHEF_URL}#input=${encodeURIComponent(chunk.Content)}`,
    "_blank",
    "noopener,noreferrer",
  );
}
</script>
<style scoped>
.chunk {
  white-space: break-spaces;
  font-family: monospace, monospace;
}
.server {
  color: #000080;
  background-color: #eeedfc;

  &.hexdump {
    margin-left: 2em;
  }
}
.server :deep(.mark) {
  background-color: #9090ff;
}
.client {
  color: #800000;
  background-color: #faeeed;
}
.client :deep(.mark) {
  background-color: #ff8e5e;
}

.v-theme--dark {
  .server {
    color: #ffffff;
    background-color: #261858;
  }

  .client {
    color: #ffffff;
    background-color: #561919;
  }
}

.break-all {
  word-break: break-all;
  overflow-wrap: break-word;
}

.chunk-direction {
  font-size: 1.5em;
  vertical-align: middle;
}

.chunk-button {
  width: 24px;
  height: 24px;
  margin-right: 4px;
  border-radius: 4px;
  font-size: 14px;
  vertical-align: middle;

  &:hover,
  &:focus-visible {
    background-color: rgba(var(--v-theme-on-surface), 0.12);
  }
}
.chunk-button--active {
  color: rgb(var(--v-theme-primary));
  background-color: rgba(var(--v-theme-primary), 0.12);
}

.iframe-content {
  max-height: 300px;
  resize: both;
  overflow: hidden;
}
.iframe-content iframe {
  max-height: 300px;
}
</style>
