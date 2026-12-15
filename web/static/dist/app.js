var __create = Object.create;
var __defProp = Object.defineProperty;
var __getOwnPropDesc = Object.getOwnPropertyDescriptor;
var __getOwnPropNames = Object.getOwnPropertyNames;
var __getProtoOf = Object.getPrototypeOf;
var __hasOwnProp = Object.prototype.hasOwnProperty;
var __commonJS = (cb, mod2) => function __require() {
  return mod2 || (0, cb[__getOwnPropNames(cb)[0]])((mod2 = { exports: {} }).exports, mod2), mod2.exports;
};
var __copyProps = (to, from, except, desc) => {
  if (from && typeof from === "object" || typeof from === "function") {
    for (let key of __getOwnPropNames(from))
      if (!__hasOwnProp.call(to, key) && key !== except)
        __defProp(to, key, { get: () => from[key], enumerable: !(desc = __getOwnPropDesc(from, key)) || desc.enumerable });
  }
  return to;
};
var __toESM = (mod2, isNodeMode, target) => (target = mod2 != null ? __create(__getProtoOf(mod2)) : {}, __copyProps(
  // If the importer is in node compatibility mode or this is not an ESM
  // file that has been converted to a CommonJS file using a Babel-
  // compatible transform (i.e. "__esModule" has not been set), then set
  // "default" to the CommonJS "module.exports" for node compatibility.
  isNodeMode || !mod2 || !mod2.__esModule ? __defProp(target, "default", { value: mod2, enumerable: true }) : target,
  mod2
));

// node_modules/qrcode/lib/can-promise.js
var require_can_promise = __commonJS({
  "node_modules/qrcode/lib/can-promise.js"(exports, module) {
    module.exports = function() {
      return typeof Promise === "function" && Promise.prototype && Promise.prototype.then;
    };
  }
});

// node_modules/qrcode/lib/core/utils.js
var require_utils = __commonJS({
  "node_modules/qrcode/lib/core/utils.js"(exports) {
    var toSJISFunction;
    var CODEWORDS_COUNT = [
      0,
      // Not used
      26,
      44,
      70,
      100,
      134,
      172,
      196,
      242,
      292,
      346,
      404,
      466,
      532,
      581,
      655,
      733,
      815,
      901,
      991,
      1085,
      1156,
      1258,
      1364,
      1474,
      1588,
      1706,
      1828,
      1921,
      2051,
      2185,
      2323,
      2465,
      2611,
      2761,
      2876,
      3034,
      3196,
      3362,
      3532,
      3706
    ];
    exports.getSymbolSize = function getSymbolSize(version) {
      if (!version) throw new Error('"version" cannot be null or undefined');
      if (version < 1 || version > 40) throw new Error('"version" should be in range from 1 to 40');
      return version * 4 + 17;
    };
    exports.getSymbolTotalCodewords = function getSymbolTotalCodewords(version) {
      return CODEWORDS_COUNT[version];
    };
    exports.getBCHDigit = function(data) {
      let digit = 0;
      while (data !== 0) {
        digit++;
        data >>>= 1;
      }
      return digit;
    };
    exports.setToSJISFunction = function setToSJISFunction(f) {
      if (typeof f !== "function") {
        throw new Error('"toSJISFunc" is not a valid function.');
      }
      toSJISFunction = f;
    };
    exports.isKanjiModeEnabled = function() {
      return typeof toSJISFunction !== "undefined";
    };
    exports.toSJIS = function toSJIS(kanji) {
      return toSJISFunction(kanji);
    };
  }
});

// node_modules/qrcode/lib/core/error-correction-level.js
var require_error_correction_level = __commonJS({
  "node_modules/qrcode/lib/core/error-correction-level.js"(exports) {
    exports.L = { bit: 1 };
    exports.M = { bit: 0 };
    exports.Q = { bit: 3 };
    exports.H = { bit: 2 };
    function fromString(string) {
      if (typeof string !== "string") {
        throw new Error("Param is not a string");
      }
      const lcStr = string.toLowerCase();
      switch (lcStr) {
        case "l":
        case "low":
          return exports.L;
        case "m":
        case "medium":
          return exports.M;
        case "q":
        case "quartile":
          return exports.Q;
        case "h":
        case "high":
          return exports.H;
        default:
          throw new Error("Unknown EC Level: " + string);
      }
    }
    exports.isValid = function isValid(level) {
      return level && typeof level.bit !== "undefined" && level.bit >= 0 && level.bit < 4;
    };
    exports.from = function from(value, defaultValue) {
      if (exports.isValid(value)) {
        return value;
      }
      try {
        return fromString(value);
      } catch (e) {
        return defaultValue;
      }
    };
  }
});

// node_modules/qrcode/lib/core/bit-buffer.js
var require_bit_buffer = __commonJS({
  "node_modules/qrcode/lib/core/bit-buffer.js"(exports, module) {
    function BitBuffer() {
      this.buffer = [];
      this.length = 0;
    }
    BitBuffer.prototype = {
      get: function(index) {
        const bufIndex = Math.floor(index / 8);
        return (this.buffer[bufIndex] >>> 7 - index % 8 & 1) === 1;
      },
      put: function(num, length) {
        for (let i = 0; i < length; i++) {
          this.putBit((num >>> length - i - 1 & 1) === 1);
        }
      },
      getLengthInBits: function() {
        return this.length;
      },
      putBit: function(bit) {
        const bufIndex = Math.floor(this.length / 8);
        if (this.buffer.length <= bufIndex) {
          this.buffer.push(0);
        }
        if (bit) {
          this.buffer[bufIndex] |= 128 >>> this.length % 8;
        }
        this.length++;
      }
    };
    module.exports = BitBuffer;
  }
});

// node_modules/qrcode/lib/core/bit-matrix.js
var require_bit_matrix = __commonJS({
  "node_modules/qrcode/lib/core/bit-matrix.js"(exports, module) {
    function BitMatrix(size) {
      if (!size || size < 1) {
        throw new Error("BitMatrix size must be defined and greater than 0");
      }
      this.size = size;
      this.data = new Uint8Array(size * size);
      this.reservedBit = new Uint8Array(size * size);
    }
    BitMatrix.prototype.set = function(row, col, value, reserved) {
      const index = row * this.size + col;
      this.data[index] = value;
      if (reserved) this.reservedBit[index] = true;
    };
    BitMatrix.prototype.get = function(row, col) {
      return this.data[row * this.size + col];
    };
    BitMatrix.prototype.xor = function(row, col, value) {
      this.data[row * this.size + col] ^= value;
    };
    BitMatrix.prototype.isReserved = function(row, col) {
      return this.reservedBit[row * this.size + col];
    };
    module.exports = BitMatrix;
  }
});

// node_modules/qrcode/lib/core/alignment-pattern.js
var require_alignment_pattern = __commonJS({
  "node_modules/qrcode/lib/core/alignment-pattern.js"(exports) {
    var getSymbolSize = require_utils().getSymbolSize;
    exports.getRowColCoords = function getRowColCoords(version) {
      if (version === 1) return [];
      const posCount = Math.floor(version / 7) + 2;
      const size = getSymbolSize(version);
      const intervals = size === 145 ? 26 : Math.ceil((size - 13) / (2 * posCount - 2)) * 2;
      const positions = [size - 7];
      for (let i = 1; i < posCount - 1; i++) {
        positions[i] = positions[i - 1] - intervals;
      }
      positions.push(6);
      return positions.reverse();
    };
    exports.getPositions = function getPositions(version) {
      const coords = [];
      const pos = exports.getRowColCoords(version);
      const posLength = pos.length;
      for (let i = 0; i < posLength; i++) {
        for (let j = 0; j < posLength; j++) {
          if (i === 0 && j === 0 || // top-left
          i === 0 && j === posLength - 1 || // bottom-left
          i === posLength - 1 && j === 0) {
            continue;
          }
          coords.push([pos[i], pos[j]]);
        }
      }
      return coords;
    };
  }
});

// node_modules/qrcode/lib/core/finder-pattern.js
var require_finder_pattern = __commonJS({
  "node_modules/qrcode/lib/core/finder-pattern.js"(exports) {
    var getSymbolSize = require_utils().getSymbolSize;
    var FINDER_PATTERN_SIZE = 7;
    exports.getPositions = function getPositions(version) {
      const size = getSymbolSize(version);
      return [
        // top-left
        [0, 0],
        // top-right
        [size - FINDER_PATTERN_SIZE, 0],
        // bottom-left
        [0, size - FINDER_PATTERN_SIZE]
      ];
    };
  }
});

// node_modules/qrcode/lib/core/mask-pattern.js
var require_mask_pattern = __commonJS({
  "node_modules/qrcode/lib/core/mask-pattern.js"(exports) {
    exports.Patterns = {
      PATTERN000: 0,
      PATTERN001: 1,
      PATTERN010: 2,
      PATTERN011: 3,
      PATTERN100: 4,
      PATTERN101: 5,
      PATTERN110: 6,
      PATTERN111: 7
    };
    var PenaltyScores = {
      N1: 3,
      N2: 3,
      N3: 40,
      N4: 10
    };
    exports.isValid = function isValid(mask) {
      return mask != null && mask !== "" && !isNaN(mask) && mask >= 0 && mask <= 7;
    };
    exports.from = function from(value) {
      return exports.isValid(value) ? parseInt(value, 10) : void 0;
    };
    exports.getPenaltyN1 = function getPenaltyN1(data) {
      const size = data.size;
      let points = 0;
      let sameCountCol = 0;
      let sameCountRow = 0;
      let lastCol = null;
      let lastRow = null;
      for (let row = 0; row < size; row++) {
        sameCountCol = sameCountRow = 0;
        lastCol = lastRow = null;
        for (let col = 0; col < size; col++) {
          let module2 = data.get(row, col);
          if (module2 === lastCol) {
            sameCountCol++;
          } else {
            if (sameCountCol >= 5) points += PenaltyScores.N1 + (sameCountCol - 5);
            lastCol = module2;
            sameCountCol = 1;
          }
          module2 = data.get(col, row);
          if (module2 === lastRow) {
            sameCountRow++;
          } else {
            if (sameCountRow >= 5) points += PenaltyScores.N1 + (sameCountRow - 5);
            lastRow = module2;
            sameCountRow = 1;
          }
        }
        if (sameCountCol >= 5) points += PenaltyScores.N1 + (sameCountCol - 5);
        if (sameCountRow >= 5) points += PenaltyScores.N1 + (sameCountRow - 5);
      }
      return points;
    };
    exports.getPenaltyN2 = function getPenaltyN2(data) {
      const size = data.size;
      let points = 0;
      for (let row = 0; row < size - 1; row++) {
        for (let col = 0; col < size - 1; col++) {
          const last = data.get(row, col) + data.get(row, col + 1) + data.get(row + 1, col) + data.get(row + 1, col + 1);
          if (last === 4 || last === 0) points++;
        }
      }
      return points * PenaltyScores.N2;
    };
    exports.getPenaltyN3 = function getPenaltyN3(data) {
      const size = data.size;
      let points = 0;
      let bitsCol = 0;
      let bitsRow = 0;
      for (let row = 0; row < size; row++) {
        bitsCol = bitsRow = 0;
        for (let col = 0; col < size; col++) {
          bitsCol = bitsCol << 1 & 2047 | data.get(row, col);
          if (col >= 10 && (bitsCol === 1488 || bitsCol === 93)) points++;
          bitsRow = bitsRow << 1 & 2047 | data.get(col, row);
          if (col >= 10 && (bitsRow === 1488 || bitsRow === 93)) points++;
        }
      }
      return points * PenaltyScores.N3;
    };
    exports.getPenaltyN4 = function getPenaltyN4(data) {
      let darkCount = 0;
      const modulesCount = data.data.length;
      for (let i = 0; i < modulesCount; i++) darkCount += data.data[i];
      const k = Math.abs(Math.ceil(darkCount * 100 / modulesCount / 5) - 10);
      return k * PenaltyScores.N4;
    };
    function getMaskAt(maskPattern, i, j) {
      switch (maskPattern) {
        case exports.Patterns.PATTERN000:
          return (i + j) % 2 === 0;
        case exports.Patterns.PATTERN001:
          return i % 2 === 0;
        case exports.Patterns.PATTERN010:
          return j % 3 === 0;
        case exports.Patterns.PATTERN011:
          return (i + j) % 3 === 0;
        case exports.Patterns.PATTERN100:
          return (Math.floor(i / 2) + Math.floor(j / 3)) % 2 === 0;
        case exports.Patterns.PATTERN101:
          return i * j % 2 + i * j % 3 === 0;
        case exports.Patterns.PATTERN110:
          return (i * j % 2 + i * j % 3) % 2 === 0;
        case exports.Patterns.PATTERN111:
          return (i * j % 3 + (i + j) % 2) % 2 === 0;
        default:
          throw new Error("bad maskPattern:" + maskPattern);
      }
    }
    exports.applyMask = function applyMask(pattern, data) {
      const size = data.size;
      for (let col = 0; col < size; col++) {
        for (let row = 0; row < size; row++) {
          if (data.isReserved(row, col)) continue;
          data.xor(row, col, getMaskAt(pattern, row, col));
        }
      }
    };
    exports.getBestMask = function getBestMask(data, setupFormatFunc) {
      const numPatterns = Object.keys(exports.Patterns).length;
      let bestPattern = 0;
      let lowerPenalty = Infinity;
      for (let p = 0; p < numPatterns; p++) {
        setupFormatFunc(p);
        exports.applyMask(p, data);
        const penalty = exports.getPenaltyN1(data) + exports.getPenaltyN2(data) + exports.getPenaltyN3(data) + exports.getPenaltyN4(data);
        exports.applyMask(p, data);
        if (penalty < lowerPenalty) {
          lowerPenalty = penalty;
          bestPattern = p;
        }
      }
      return bestPattern;
    };
  }
});

// node_modules/qrcode/lib/core/error-correction-code.js
var require_error_correction_code = __commonJS({
  "node_modules/qrcode/lib/core/error-correction-code.js"(exports) {
    var ECLevel = require_error_correction_level();
    var EC_BLOCKS_TABLE = [
      // L  M  Q  H
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      1,
      2,
      2,
      1,
      2,
      2,
      4,
      1,
      2,
      4,
      4,
      2,
      4,
      4,
      4,
      2,
      4,
      6,
      5,
      2,
      4,
      6,
      6,
      2,
      5,
      8,
      8,
      4,
      5,
      8,
      8,
      4,
      5,
      8,
      11,
      4,
      8,
      10,
      11,
      4,
      9,
      12,
      16,
      4,
      9,
      16,
      16,
      6,
      10,
      12,
      18,
      6,
      10,
      17,
      16,
      6,
      11,
      16,
      19,
      6,
      13,
      18,
      21,
      7,
      14,
      21,
      25,
      8,
      16,
      20,
      25,
      8,
      17,
      23,
      25,
      9,
      17,
      23,
      34,
      9,
      18,
      25,
      30,
      10,
      20,
      27,
      32,
      12,
      21,
      29,
      35,
      12,
      23,
      34,
      37,
      12,
      25,
      34,
      40,
      13,
      26,
      35,
      42,
      14,
      28,
      38,
      45,
      15,
      29,
      40,
      48,
      16,
      31,
      43,
      51,
      17,
      33,
      45,
      54,
      18,
      35,
      48,
      57,
      19,
      37,
      51,
      60,
      19,
      38,
      53,
      63,
      20,
      40,
      56,
      66,
      21,
      43,
      59,
      70,
      22,
      45,
      62,
      74,
      24,
      47,
      65,
      77,
      25,
      49,
      68,
      81
    ];
    var EC_CODEWORDS_TABLE = [
      // L  M  Q  H
      7,
      10,
      13,
      17,
      10,
      16,
      22,
      28,
      15,
      26,
      36,
      44,
      20,
      36,
      52,
      64,
      26,
      48,
      72,
      88,
      36,
      64,
      96,
      112,
      40,
      72,
      108,
      130,
      48,
      88,
      132,
      156,
      60,
      110,
      160,
      192,
      72,
      130,
      192,
      224,
      80,
      150,
      224,
      264,
      96,
      176,
      260,
      308,
      104,
      198,
      288,
      352,
      120,
      216,
      320,
      384,
      132,
      240,
      360,
      432,
      144,
      280,
      408,
      480,
      168,
      308,
      448,
      532,
      180,
      338,
      504,
      588,
      196,
      364,
      546,
      650,
      224,
      416,
      600,
      700,
      224,
      442,
      644,
      750,
      252,
      476,
      690,
      816,
      270,
      504,
      750,
      900,
      300,
      560,
      810,
      960,
      312,
      588,
      870,
      1050,
      336,
      644,
      952,
      1110,
      360,
      700,
      1020,
      1200,
      390,
      728,
      1050,
      1260,
      420,
      784,
      1140,
      1350,
      450,
      812,
      1200,
      1440,
      480,
      868,
      1290,
      1530,
      510,
      924,
      1350,
      1620,
      540,
      980,
      1440,
      1710,
      570,
      1036,
      1530,
      1800,
      570,
      1064,
      1590,
      1890,
      600,
      1120,
      1680,
      1980,
      630,
      1204,
      1770,
      2100,
      660,
      1260,
      1860,
      2220,
      720,
      1316,
      1950,
      2310,
      750,
      1372,
      2040,
      2430
    ];
    exports.getBlocksCount = function getBlocksCount(version, errorCorrectionLevel) {
      switch (errorCorrectionLevel) {
        case ECLevel.L:
          return EC_BLOCKS_TABLE[(version - 1) * 4 + 0];
        case ECLevel.M:
          return EC_BLOCKS_TABLE[(version - 1) * 4 + 1];
        case ECLevel.Q:
          return EC_BLOCKS_TABLE[(version - 1) * 4 + 2];
        case ECLevel.H:
          return EC_BLOCKS_TABLE[(version - 1) * 4 + 3];
        default:
          return void 0;
      }
    };
    exports.getTotalCodewordsCount = function getTotalCodewordsCount(version, errorCorrectionLevel) {
      switch (errorCorrectionLevel) {
        case ECLevel.L:
          return EC_CODEWORDS_TABLE[(version - 1) * 4 + 0];
        case ECLevel.M:
          return EC_CODEWORDS_TABLE[(version - 1) * 4 + 1];
        case ECLevel.Q:
          return EC_CODEWORDS_TABLE[(version - 1) * 4 + 2];
        case ECLevel.H:
          return EC_CODEWORDS_TABLE[(version - 1) * 4 + 3];
        default:
          return void 0;
      }
    };
  }
});

// node_modules/qrcode/lib/core/galois-field.js
var require_galois_field = __commonJS({
  "node_modules/qrcode/lib/core/galois-field.js"(exports) {
    var EXP_TABLE = new Uint8Array(512);
    var LOG_TABLE = new Uint8Array(256);
    (function initTables() {
      let x = 1;
      for (let i = 0; i < 255; i++) {
        EXP_TABLE[i] = x;
        LOG_TABLE[x] = i;
        x <<= 1;
        if (x & 256) {
          x ^= 285;
        }
      }
      for (let i = 255; i < 512; i++) {
        EXP_TABLE[i] = EXP_TABLE[i - 255];
      }
    })();
    exports.log = function log(n) {
      if (n < 1) throw new Error("log(" + n + ")");
      return LOG_TABLE[n];
    };
    exports.exp = function exp(n) {
      return EXP_TABLE[n];
    };
    exports.mul = function mul(x, y) {
      if (x === 0 || y === 0) return 0;
      return EXP_TABLE[LOG_TABLE[x] + LOG_TABLE[y]];
    };
  }
});

// node_modules/qrcode/lib/core/polynomial.js
var require_polynomial = __commonJS({
  "node_modules/qrcode/lib/core/polynomial.js"(exports) {
    var GF = require_galois_field();
    exports.mul = function mul(p1, p2) {
      const coeff = new Uint8Array(p1.length + p2.length - 1);
      for (let i = 0; i < p1.length; i++) {
        for (let j = 0; j < p2.length; j++) {
          coeff[i + j] ^= GF.mul(p1[i], p2[j]);
        }
      }
      return coeff;
    };
    exports.mod = function mod2(divident, divisor) {
      let result2 = new Uint8Array(divident);
      while (result2.length - divisor.length >= 0) {
        const coeff = result2[0];
        for (let i = 0; i < divisor.length; i++) {
          result2[i] ^= GF.mul(divisor[i], coeff);
        }
        let offset = 0;
        while (offset < result2.length && result2[offset] === 0) offset++;
        result2 = result2.slice(offset);
      }
      return result2;
    };
    exports.generateECPolynomial = function generateECPolynomial(degree) {
      let poly = new Uint8Array([1]);
      for (let i = 0; i < degree; i++) {
        poly = exports.mul(poly, new Uint8Array([1, GF.exp(i)]));
      }
      return poly;
    };
  }
});

// node_modules/qrcode/lib/core/reed-solomon-encoder.js
var require_reed_solomon_encoder = __commonJS({
  "node_modules/qrcode/lib/core/reed-solomon-encoder.js"(exports, module) {
    var Polynomial = require_polynomial();
    function ReedSolomonEncoder(degree) {
      this.genPoly = void 0;
      this.degree = degree;
      if (this.degree) this.initialize(this.degree);
    }
    ReedSolomonEncoder.prototype.initialize = function initialize(degree) {
      this.degree = degree;
      this.genPoly = Polynomial.generateECPolynomial(this.degree);
    };
    ReedSolomonEncoder.prototype.encode = function encode(data) {
      if (!this.genPoly) {
        throw new Error("Encoder not initialized");
      }
      const paddedData = new Uint8Array(data.length + this.degree);
      paddedData.set(data);
      const remainder = Polynomial.mod(paddedData, this.genPoly);
      const start = this.degree - remainder.length;
      if (start > 0) {
        const buff = new Uint8Array(this.degree);
        buff.set(remainder, start);
        return buff;
      }
      return remainder;
    };
    module.exports = ReedSolomonEncoder;
  }
});

// node_modules/qrcode/lib/core/version-check.js
var require_version_check = __commonJS({
  "node_modules/qrcode/lib/core/version-check.js"(exports) {
    exports.isValid = function isValid(version) {
      return !isNaN(version) && version >= 1 && version <= 40;
    };
  }
});

// node_modules/qrcode/lib/core/regex.js
var require_regex = __commonJS({
  "node_modules/qrcode/lib/core/regex.js"(exports) {
    var numeric = "[0-9]+";
    var alphanumeric = "[A-Z $%*+\\-./:]+";
    var kanji = "(?:[u3000-u303F]|[u3040-u309F]|[u30A0-u30FF]|[uFF00-uFFEF]|[u4E00-u9FAF]|[u2605-u2606]|[u2190-u2195]|u203B|[u2010u2015u2018u2019u2025u2026u201Cu201Du2225u2260]|[u0391-u0451]|[u00A7u00A8u00B1u00B4u00D7u00F7])+";
    kanji = kanji.replace(/u/g, "\\u");
    var byte = "(?:(?![A-Z0-9 $%*+\\-./:]|" + kanji + ")(?:.|[\r\n]))+";
    exports.KANJI = new RegExp(kanji, "g");
    exports.BYTE_KANJI = new RegExp("[^A-Z0-9 $%*+\\-./:]+", "g");
    exports.BYTE = new RegExp(byte, "g");
    exports.NUMERIC = new RegExp(numeric, "g");
    exports.ALPHANUMERIC = new RegExp(alphanumeric, "g");
    var TEST_KANJI = new RegExp("^" + kanji + "$");
    var TEST_NUMERIC = new RegExp("^" + numeric + "$");
    var TEST_ALPHANUMERIC = new RegExp("^[A-Z0-9 $%*+\\-./:]+$");
    exports.testKanji = function testKanji(str) {
      return TEST_KANJI.test(str);
    };
    exports.testNumeric = function testNumeric(str) {
      return TEST_NUMERIC.test(str);
    };
    exports.testAlphanumeric = function testAlphanumeric(str) {
      return TEST_ALPHANUMERIC.test(str);
    };
  }
});

// node_modules/qrcode/lib/core/mode.js
var require_mode = __commonJS({
  "node_modules/qrcode/lib/core/mode.js"(exports) {
    var VersionCheck = require_version_check();
    var Regex = require_regex();
    exports.NUMERIC = {
      id: "Numeric",
      bit: 1 << 0,
      ccBits: [10, 12, 14]
    };
    exports.ALPHANUMERIC = {
      id: "Alphanumeric",
      bit: 1 << 1,
      ccBits: [9, 11, 13]
    };
    exports.BYTE = {
      id: "Byte",
      bit: 1 << 2,
      ccBits: [8, 16, 16]
    };
    exports.KANJI = {
      id: "Kanji",
      bit: 1 << 3,
      ccBits: [8, 10, 12]
    };
    exports.MIXED = {
      bit: -1
    };
    exports.getCharCountIndicator = function getCharCountIndicator(mode, version) {
      if (!mode.ccBits) throw new Error("Invalid mode: " + mode);
      if (!VersionCheck.isValid(version)) {
        throw new Error("Invalid version: " + version);
      }
      if (version >= 1 && version < 10) return mode.ccBits[0];
      else if (version < 27) return mode.ccBits[1];
      return mode.ccBits[2];
    };
    exports.getBestModeForData = function getBestModeForData(dataStr) {
      if (Regex.testNumeric(dataStr)) return exports.NUMERIC;
      else if (Regex.testAlphanumeric(dataStr)) return exports.ALPHANUMERIC;
      else if (Regex.testKanji(dataStr)) return exports.KANJI;
      else return exports.BYTE;
    };
    exports.toString = function toString(mode) {
      if (mode && mode.id) return mode.id;
      throw new Error("Invalid mode");
    };
    exports.isValid = function isValid(mode) {
      return mode && mode.bit && mode.ccBits;
    };
    function fromString(string) {
      if (typeof string !== "string") {
        throw new Error("Param is not a string");
      }
      const lcStr = string.toLowerCase();
      switch (lcStr) {
        case "numeric":
          return exports.NUMERIC;
        case "alphanumeric":
          return exports.ALPHANUMERIC;
        case "kanji":
          return exports.KANJI;
        case "byte":
          return exports.BYTE;
        default:
          throw new Error("Unknown mode: " + string);
      }
    }
    exports.from = function from(value, defaultValue) {
      if (exports.isValid(value)) {
        return value;
      }
      try {
        return fromString(value);
      } catch (e) {
        return defaultValue;
      }
    };
  }
});

// node_modules/qrcode/lib/core/version.js
var require_version = __commonJS({
  "node_modules/qrcode/lib/core/version.js"(exports) {
    var Utils = require_utils();
    var ECCode = require_error_correction_code();
    var ECLevel = require_error_correction_level();
    var Mode = require_mode();
    var VersionCheck = require_version_check();
    var G18 = 1 << 12 | 1 << 11 | 1 << 10 | 1 << 9 | 1 << 8 | 1 << 5 | 1 << 2 | 1 << 0;
    var G18_BCH = Utils.getBCHDigit(G18);
    function getBestVersionForDataLength(mode, length, errorCorrectionLevel) {
      for (let currentVersion = 1; currentVersion <= 40; currentVersion++) {
        if (length <= exports.getCapacity(currentVersion, errorCorrectionLevel, mode)) {
          return currentVersion;
        }
      }
      return void 0;
    }
    function getReservedBitsCount(mode, version) {
      return Mode.getCharCountIndicator(mode, version) + 4;
    }
    function getTotalBitsFromDataArray(segments, version) {
      let totalBits = 0;
      segments.forEach(function(data) {
        const reservedBits = getReservedBitsCount(data.mode, version);
        totalBits += reservedBits + data.getBitsLength();
      });
      return totalBits;
    }
    function getBestVersionForMixedData(segments, errorCorrectionLevel) {
      for (let currentVersion = 1; currentVersion <= 40; currentVersion++) {
        const length = getTotalBitsFromDataArray(segments, currentVersion);
        if (length <= exports.getCapacity(currentVersion, errorCorrectionLevel, Mode.MIXED)) {
          return currentVersion;
        }
      }
      return void 0;
    }
    exports.from = function from(value, defaultValue) {
      if (VersionCheck.isValid(value)) {
        return parseInt(value, 10);
      }
      return defaultValue;
    };
    exports.getCapacity = function getCapacity(version, errorCorrectionLevel, mode) {
      if (!VersionCheck.isValid(version)) {
        throw new Error("Invalid QR Code version");
      }
      if (typeof mode === "undefined") mode = Mode.BYTE;
      const totalCodewords = Utils.getSymbolTotalCodewords(version);
      const ecTotalCodewords = ECCode.getTotalCodewordsCount(version, errorCorrectionLevel);
      const dataTotalCodewordsBits = (totalCodewords - ecTotalCodewords) * 8;
      if (mode === Mode.MIXED) return dataTotalCodewordsBits;
      const usableBits = dataTotalCodewordsBits - getReservedBitsCount(mode, version);
      switch (mode) {
        case Mode.NUMERIC:
          return Math.floor(usableBits / 10 * 3);
        case Mode.ALPHANUMERIC:
          return Math.floor(usableBits / 11 * 2);
        case Mode.KANJI:
          return Math.floor(usableBits / 13);
        case Mode.BYTE:
        default:
          return Math.floor(usableBits / 8);
      }
    };
    exports.getBestVersionForData = function getBestVersionForData(data, errorCorrectionLevel) {
      let seg;
      const ecl = ECLevel.from(errorCorrectionLevel, ECLevel.M);
      if (Array.isArray(data)) {
        if (data.length > 1) {
          return getBestVersionForMixedData(data, ecl);
        }
        if (data.length === 0) {
          return 1;
        }
        seg = data[0];
      } else {
        seg = data;
      }
      return getBestVersionForDataLength(seg.mode, seg.getLength(), ecl);
    };
    exports.getEncodedBits = function getEncodedBits(version) {
      if (!VersionCheck.isValid(version) || version < 7) {
        throw new Error("Invalid QR Code version");
      }
      let d = version << 12;
      while (Utils.getBCHDigit(d) - G18_BCH >= 0) {
        d ^= G18 << Utils.getBCHDigit(d) - G18_BCH;
      }
      return version << 12 | d;
    };
  }
});

// node_modules/qrcode/lib/core/format-info.js
var require_format_info = __commonJS({
  "node_modules/qrcode/lib/core/format-info.js"(exports) {
    var Utils = require_utils();
    var G15 = 1 << 10 | 1 << 8 | 1 << 5 | 1 << 4 | 1 << 2 | 1 << 1 | 1 << 0;
    var G15_MASK = 1 << 14 | 1 << 12 | 1 << 10 | 1 << 4 | 1 << 1;
    var G15_BCH = Utils.getBCHDigit(G15);
    exports.getEncodedBits = function getEncodedBits(errorCorrectionLevel, mask) {
      const data = errorCorrectionLevel.bit << 3 | mask;
      let d = data << 10;
      while (Utils.getBCHDigit(d) - G15_BCH >= 0) {
        d ^= G15 << Utils.getBCHDigit(d) - G15_BCH;
      }
      return (data << 10 | d) ^ G15_MASK;
    };
  }
});

// node_modules/qrcode/lib/core/numeric-data.js
var require_numeric_data = __commonJS({
  "node_modules/qrcode/lib/core/numeric-data.js"(exports, module) {
    var Mode = require_mode();
    function NumericData(data) {
      this.mode = Mode.NUMERIC;
      this.data = data.toString();
    }
    NumericData.getBitsLength = function getBitsLength(length) {
      return 10 * Math.floor(length / 3) + (length % 3 ? length % 3 * 3 + 1 : 0);
    };
    NumericData.prototype.getLength = function getLength() {
      return this.data.length;
    };
    NumericData.prototype.getBitsLength = function getBitsLength() {
      return NumericData.getBitsLength(this.data.length);
    };
    NumericData.prototype.write = function write(bitBuffer) {
      let i, group, value;
      for (i = 0; i + 3 <= this.data.length; i += 3) {
        group = this.data.substr(i, 3);
        value = parseInt(group, 10);
        bitBuffer.put(value, 10);
      }
      const remainingNum = this.data.length - i;
      if (remainingNum > 0) {
        group = this.data.substr(i);
        value = parseInt(group, 10);
        bitBuffer.put(value, remainingNum * 3 + 1);
      }
    };
    module.exports = NumericData;
  }
});

// node_modules/qrcode/lib/core/alphanumeric-data.js
var require_alphanumeric_data = __commonJS({
  "node_modules/qrcode/lib/core/alphanumeric-data.js"(exports, module) {
    var Mode = require_mode();
    var ALPHA_NUM_CHARS = [
      "0",
      "1",
      "2",
      "3",
      "4",
      "5",
      "6",
      "7",
      "8",
      "9",
      "A",
      "B",
      "C",
      "D",
      "E",
      "F",
      "G",
      "H",
      "I",
      "J",
      "K",
      "L",
      "M",
      "N",
      "O",
      "P",
      "Q",
      "R",
      "S",
      "T",
      "U",
      "V",
      "W",
      "X",
      "Y",
      "Z",
      " ",
      "$",
      "%",
      "*",
      "+",
      "-",
      ".",
      "/",
      ":"
    ];
    function AlphanumericData(data) {
      this.mode = Mode.ALPHANUMERIC;
      this.data = data;
    }
    AlphanumericData.getBitsLength = function getBitsLength(length) {
      return 11 * Math.floor(length / 2) + 6 * (length % 2);
    };
    AlphanumericData.prototype.getLength = function getLength() {
      return this.data.length;
    };
    AlphanumericData.prototype.getBitsLength = function getBitsLength() {
      return AlphanumericData.getBitsLength(this.data.length);
    };
    AlphanumericData.prototype.write = function write(bitBuffer) {
      let i;
      for (i = 0; i + 2 <= this.data.length; i += 2) {
        let value = ALPHA_NUM_CHARS.indexOf(this.data[i]) * 45;
        value += ALPHA_NUM_CHARS.indexOf(this.data[i + 1]);
        bitBuffer.put(value, 11);
      }
      if (this.data.length % 2) {
        bitBuffer.put(ALPHA_NUM_CHARS.indexOf(this.data[i]), 6);
      }
    };
    module.exports = AlphanumericData;
  }
});

// node_modules/qrcode/lib/core/byte-data.js
var require_byte_data = __commonJS({
  "node_modules/qrcode/lib/core/byte-data.js"(exports, module) {
    var Mode = require_mode();
    function ByteData(data) {
      this.mode = Mode.BYTE;
      if (typeof data === "string") {
        this.data = new TextEncoder().encode(data);
      } else {
        this.data = new Uint8Array(data);
      }
    }
    ByteData.getBitsLength = function getBitsLength(length) {
      return length * 8;
    };
    ByteData.prototype.getLength = function getLength() {
      return this.data.length;
    };
    ByteData.prototype.getBitsLength = function getBitsLength() {
      return ByteData.getBitsLength(this.data.length);
    };
    ByteData.prototype.write = function(bitBuffer) {
      for (let i = 0, l = this.data.length; i < l; i++) {
        bitBuffer.put(this.data[i], 8);
      }
    };
    module.exports = ByteData;
  }
});

// node_modules/qrcode/lib/core/kanji-data.js
var require_kanji_data = __commonJS({
  "node_modules/qrcode/lib/core/kanji-data.js"(exports, module) {
    var Mode = require_mode();
    var Utils = require_utils();
    function KanjiData(data) {
      this.mode = Mode.KANJI;
      this.data = data;
    }
    KanjiData.getBitsLength = function getBitsLength(length) {
      return length * 13;
    };
    KanjiData.prototype.getLength = function getLength() {
      return this.data.length;
    };
    KanjiData.prototype.getBitsLength = function getBitsLength() {
      return KanjiData.getBitsLength(this.data.length);
    };
    KanjiData.prototype.write = function(bitBuffer) {
      let i;
      for (i = 0; i < this.data.length; i++) {
        let value = Utils.toSJIS(this.data[i]);
        if (value >= 33088 && value <= 40956) {
          value -= 33088;
        } else if (value >= 57408 && value <= 60351) {
          value -= 49472;
        } else {
          throw new Error(
            "Invalid SJIS character: " + this.data[i] + "\nMake sure your charset is UTF-8"
          );
        }
        value = (value >>> 8 & 255) * 192 + (value & 255);
        bitBuffer.put(value, 13);
      }
    };
    module.exports = KanjiData;
  }
});

// node_modules/dijkstrajs/dijkstra.js
var require_dijkstra = __commonJS({
  "node_modules/dijkstrajs/dijkstra.js"(exports, module) {
    "use strict";
    var dijkstra = {
      single_source_shortest_paths: function(graph, s, d) {
        var predecessors = {};
        var costs = {};
        costs[s] = 0;
        var open = dijkstra.PriorityQueue.make();
        open.push(s, 0);
        var closest, u, v, cost_of_s_to_u, adjacent_nodes, cost_of_e, cost_of_s_to_u_plus_cost_of_e, cost_of_s_to_v, first_visit;
        while (!open.empty()) {
          closest = open.pop();
          u = closest.value;
          cost_of_s_to_u = closest.cost;
          adjacent_nodes = graph[u] || {};
          for (v in adjacent_nodes) {
            if (adjacent_nodes.hasOwnProperty(v)) {
              cost_of_e = adjacent_nodes[v];
              cost_of_s_to_u_plus_cost_of_e = cost_of_s_to_u + cost_of_e;
              cost_of_s_to_v = costs[v];
              first_visit = typeof costs[v] === "undefined";
              if (first_visit || cost_of_s_to_v > cost_of_s_to_u_plus_cost_of_e) {
                costs[v] = cost_of_s_to_u_plus_cost_of_e;
                open.push(v, cost_of_s_to_u_plus_cost_of_e);
                predecessors[v] = u;
              }
            }
          }
        }
        if (typeof d !== "undefined" && typeof costs[d] === "undefined") {
          var msg = ["Could not find a path from ", s, " to ", d, "."].join("");
          throw new Error(msg);
        }
        return predecessors;
      },
      extract_shortest_path_from_predecessor_list: function(predecessors, d) {
        var nodes = [];
        var u = d;
        var predecessor;
        while (u) {
          nodes.push(u);
          predecessor = predecessors[u];
          u = predecessors[u];
        }
        nodes.reverse();
        return nodes;
      },
      find_path: function(graph, s, d) {
        var predecessors = dijkstra.single_source_shortest_paths(graph, s, d);
        return dijkstra.extract_shortest_path_from_predecessor_list(
          predecessors,
          d
        );
      },
      /**
       * A very naive priority queue implementation.
       */
      PriorityQueue: {
        make: function(opts) {
          var T = dijkstra.PriorityQueue, t = {}, key;
          opts = opts || {};
          for (key in T) {
            if (T.hasOwnProperty(key)) {
              t[key] = T[key];
            }
          }
          t.queue = [];
          t.sorter = opts.sorter || T.default_sorter;
          return t;
        },
        default_sorter: function(a, b) {
          return a.cost - b.cost;
        },
        /**
         * Add a new item to the queue and ensure the highest priority element
         * is at the front of the queue.
         */
        push: function(value, cost) {
          var item = { value, cost };
          this.queue.push(item);
          this.queue.sort(this.sorter);
        },
        /**
         * Return the highest priority element in the queue.
         */
        pop: function() {
          return this.queue.shift();
        },
        empty: function() {
          return this.queue.length === 0;
        }
      }
    };
    if (typeof module !== "undefined") {
      module.exports = dijkstra;
    }
  }
});

// node_modules/qrcode/lib/core/segments.js
var require_segments = __commonJS({
  "node_modules/qrcode/lib/core/segments.js"(exports) {
    var Mode = require_mode();
    var NumericData = require_numeric_data();
    var AlphanumericData = require_alphanumeric_data();
    var ByteData = require_byte_data();
    var KanjiData = require_kanji_data();
    var Regex = require_regex();
    var Utils = require_utils();
    var dijkstra = require_dijkstra();
    function getStringByteLength(str) {
      return unescape(encodeURIComponent(str)).length;
    }
    function getSegments(regex, mode, str) {
      const segments = [];
      let result2;
      while ((result2 = regex.exec(str)) !== null) {
        segments.push({
          data: result2[0],
          index: result2.index,
          mode,
          length: result2[0].length
        });
      }
      return segments;
    }
    function getSegmentsFromString(dataStr) {
      const numSegs = getSegments(Regex.NUMERIC, Mode.NUMERIC, dataStr);
      const alphaNumSegs = getSegments(Regex.ALPHANUMERIC, Mode.ALPHANUMERIC, dataStr);
      let byteSegs;
      let kanjiSegs;
      if (Utils.isKanjiModeEnabled()) {
        byteSegs = getSegments(Regex.BYTE, Mode.BYTE, dataStr);
        kanjiSegs = getSegments(Regex.KANJI, Mode.KANJI, dataStr);
      } else {
        byteSegs = getSegments(Regex.BYTE_KANJI, Mode.BYTE, dataStr);
        kanjiSegs = [];
      }
      const segs = numSegs.concat(alphaNumSegs, byteSegs, kanjiSegs);
      return segs.sort(function(s1, s2) {
        return s1.index - s2.index;
      }).map(function(obj) {
        return {
          data: obj.data,
          mode: obj.mode,
          length: obj.length
        };
      });
    }
    function getSegmentBitsLength(length, mode) {
      switch (mode) {
        case Mode.NUMERIC:
          return NumericData.getBitsLength(length);
        case Mode.ALPHANUMERIC:
          return AlphanumericData.getBitsLength(length);
        case Mode.KANJI:
          return KanjiData.getBitsLength(length);
        case Mode.BYTE:
          return ByteData.getBitsLength(length);
      }
    }
    function mergeSegments(segs) {
      return segs.reduce(function(acc, curr) {
        const prevSeg = acc.length - 1 >= 0 ? acc[acc.length - 1] : null;
        if (prevSeg && prevSeg.mode === curr.mode) {
          acc[acc.length - 1].data += curr.data;
          return acc;
        }
        acc.push(curr);
        return acc;
      }, []);
    }
    function buildNodes(segs) {
      const nodes = [];
      for (let i = 0; i < segs.length; i++) {
        const seg = segs[i];
        switch (seg.mode) {
          case Mode.NUMERIC:
            nodes.push([
              seg,
              { data: seg.data, mode: Mode.ALPHANUMERIC, length: seg.length },
              { data: seg.data, mode: Mode.BYTE, length: seg.length }
            ]);
            break;
          case Mode.ALPHANUMERIC:
            nodes.push([
              seg,
              { data: seg.data, mode: Mode.BYTE, length: seg.length }
            ]);
            break;
          case Mode.KANJI:
            nodes.push([
              seg,
              { data: seg.data, mode: Mode.BYTE, length: getStringByteLength(seg.data) }
            ]);
            break;
          case Mode.BYTE:
            nodes.push([
              { data: seg.data, mode: Mode.BYTE, length: getStringByteLength(seg.data) }
            ]);
        }
      }
      return nodes;
    }
    function buildGraph(nodes, version) {
      const table = {};
      const graph = { start: {} };
      let prevNodeIds = ["start"];
      for (let i = 0; i < nodes.length; i++) {
        const nodeGroup = nodes[i];
        const currentNodeIds = [];
        for (let j = 0; j < nodeGroup.length; j++) {
          const node = nodeGroup[j];
          const key = "" + i + j;
          currentNodeIds.push(key);
          table[key] = { node, lastCount: 0 };
          graph[key] = {};
          for (let n = 0; n < prevNodeIds.length; n++) {
            const prevNodeId = prevNodeIds[n];
            if (table[prevNodeId] && table[prevNodeId].node.mode === node.mode) {
              graph[prevNodeId][key] = getSegmentBitsLength(table[prevNodeId].lastCount + node.length, node.mode) - getSegmentBitsLength(table[prevNodeId].lastCount, node.mode);
              table[prevNodeId].lastCount += node.length;
            } else {
              if (table[prevNodeId]) table[prevNodeId].lastCount = node.length;
              graph[prevNodeId][key] = getSegmentBitsLength(node.length, node.mode) + 4 + Mode.getCharCountIndicator(node.mode, version);
            }
          }
        }
        prevNodeIds = currentNodeIds;
      }
      for (let n = 0; n < prevNodeIds.length; n++) {
        graph[prevNodeIds[n]].end = 0;
      }
      return { map: graph, table };
    }
    function buildSingleSegment(data, modesHint) {
      let mode;
      const bestMode = Mode.getBestModeForData(data);
      mode = Mode.from(modesHint, bestMode);
      if (mode !== Mode.BYTE && mode.bit < bestMode.bit) {
        throw new Error('"' + data + '" cannot be encoded with mode ' + Mode.toString(mode) + ".\n Suggested mode is: " + Mode.toString(bestMode));
      }
      if (mode === Mode.KANJI && !Utils.isKanjiModeEnabled()) {
        mode = Mode.BYTE;
      }
      switch (mode) {
        case Mode.NUMERIC:
          return new NumericData(data);
        case Mode.ALPHANUMERIC:
          return new AlphanumericData(data);
        case Mode.KANJI:
          return new KanjiData(data);
        case Mode.BYTE:
          return new ByteData(data);
      }
    }
    exports.fromArray = function fromArray(array) {
      return array.reduce(function(acc, seg) {
        if (typeof seg === "string") {
          acc.push(buildSingleSegment(seg, null));
        } else if (seg.data) {
          acc.push(buildSingleSegment(seg.data, seg.mode));
        }
        return acc;
      }, []);
    };
    exports.fromString = function fromString(data, version) {
      const segs = getSegmentsFromString(data, Utils.isKanjiModeEnabled());
      const nodes = buildNodes(segs);
      const graph = buildGraph(nodes, version);
      const path = dijkstra.find_path(graph.map, "start", "end");
      const optimizedSegs = [];
      for (let i = 1; i < path.length - 1; i++) {
        optimizedSegs.push(graph.table[path[i]].node);
      }
      return exports.fromArray(mergeSegments(optimizedSegs));
    };
    exports.rawSplit = function rawSplit(data) {
      return exports.fromArray(
        getSegmentsFromString(data, Utils.isKanjiModeEnabled())
      );
    };
  }
});

// node_modules/qrcode/lib/core/qrcode.js
var require_qrcode = __commonJS({
  "node_modules/qrcode/lib/core/qrcode.js"(exports) {
    var Utils = require_utils();
    var ECLevel = require_error_correction_level();
    var BitBuffer = require_bit_buffer();
    var BitMatrix = require_bit_matrix();
    var AlignmentPattern = require_alignment_pattern();
    var FinderPattern = require_finder_pattern();
    var MaskPattern = require_mask_pattern();
    var ECCode = require_error_correction_code();
    var ReedSolomonEncoder = require_reed_solomon_encoder();
    var Version = require_version();
    var FormatInfo = require_format_info();
    var Mode = require_mode();
    var Segments = require_segments();
    function setupFinderPattern(matrix, version) {
      const size = matrix.size;
      const pos = FinderPattern.getPositions(version);
      for (let i = 0; i < pos.length; i++) {
        const row = pos[i][0];
        const col = pos[i][1];
        for (let r = -1; r <= 7; r++) {
          if (row + r <= -1 || size <= row + r) continue;
          for (let c = -1; c <= 7; c++) {
            if (col + c <= -1 || size <= col + c) continue;
            if (r >= 0 && r <= 6 && (c === 0 || c === 6) || c >= 0 && c <= 6 && (r === 0 || r === 6) || r >= 2 && r <= 4 && c >= 2 && c <= 4) {
              matrix.set(row + r, col + c, true, true);
            } else {
              matrix.set(row + r, col + c, false, true);
            }
          }
        }
      }
    }
    function setupTimingPattern(matrix) {
      const size = matrix.size;
      for (let r = 8; r < size - 8; r++) {
        const value = r % 2 === 0;
        matrix.set(r, 6, value, true);
        matrix.set(6, r, value, true);
      }
    }
    function setupAlignmentPattern(matrix, version) {
      const pos = AlignmentPattern.getPositions(version);
      for (let i = 0; i < pos.length; i++) {
        const row = pos[i][0];
        const col = pos[i][1];
        for (let r = -2; r <= 2; r++) {
          for (let c = -2; c <= 2; c++) {
            if (r === -2 || r === 2 || c === -2 || c === 2 || r === 0 && c === 0) {
              matrix.set(row + r, col + c, true, true);
            } else {
              matrix.set(row + r, col + c, false, true);
            }
          }
        }
      }
    }
    function setupVersionInfo(matrix, version) {
      const size = matrix.size;
      const bits = Version.getEncodedBits(version);
      let row, col, mod2;
      for (let i = 0; i < 18; i++) {
        row = Math.floor(i / 3);
        col = i % 3 + size - 8 - 3;
        mod2 = (bits >> i & 1) === 1;
        matrix.set(row, col, mod2, true);
        matrix.set(col, row, mod2, true);
      }
    }
    function setupFormatInfo(matrix, errorCorrectionLevel, maskPattern) {
      const size = matrix.size;
      const bits = FormatInfo.getEncodedBits(errorCorrectionLevel, maskPattern);
      let i, mod2;
      for (i = 0; i < 15; i++) {
        mod2 = (bits >> i & 1) === 1;
        if (i < 6) {
          matrix.set(i, 8, mod2, true);
        } else if (i < 8) {
          matrix.set(i + 1, 8, mod2, true);
        } else {
          matrix.set(size - 15 + i, 8, mod2, true);
        }
        if (i < 8) {
          matrix.set(8, size - i - 1, mod2, true);
        } else if (i < 9) {
          matrix.set(8, 15 - i - 1 + 1, mod2, true);
        } else {
          matrix.set(8, 15 - i - 1, mod2, true);
        }
      }
      matrix.set(size - 8, 8, 1, true);
    }
    function setupData(matrix, data) {
      const size = matrix.size;
      let inc = -1;
      let row = size - 1;
      let bitIndex = 7;
      let byteIndex = 0;
      for (let col = size - 1; col > 0; col -= 2) {
        if (col === 6) col--;
        while (true) {
          for (let c = 0; c < 2; c++) {
            if (!matrix.isReserved(row, col - c)) {
              let dark = false;
              if (byteIndex < data.length) {
                dark = (data[byteIndex] >>> bitIndex & 1) === 1;
              }
              matrix.set(row, col - c, dark);
              bitIndex--;
              if (bitIndex === -1) {
                byteIndex++;
                bitIndex = 7;
              }
            }
          }
          row += inc;
          if (row < 0 || size <= row) {
            row -= inc;
            inc = -inc;
            break;
          }
        }
      }
    }
    function createData(version, errorCorrectionLevel, segments) {
      const buffer = new BitBuffer();
      segments.forEach(function(data) {
        buffer.put(data.mode.bit, 4);
        buffer.put(data.getLength(), Mode.getCharCountIndicator(data.mode, version));
        data.write(buffer);
      });
      const totalCodewords = Utils.getSymbolTotalCodewords(version);
      const ecTotalCodewords = ECCode.getTotalCodewordsCount(version, errorCorrectionLevel);
      const dataTotalCodewordsBits = (totalCodewords - ecTotalCodewords) * 8;
      if (buffer.getLengthInBits() + 4 <= dataTotalCodewordsBits) {
        buffer.put(0, 4);
      }
      while (buffer.getLengthInBits() % 8 !== 0) {
        buffer.putBit(0);
      }
      const remainingByte = (dataTotalCodewordsBits - buffer.getLengthInBits()) / 8;
      for (let i = 0; i < remainingByte; i++) {
        buffer.put(i % 2 ? 17 : 236, 8);
      }
      return createCodewords(buffer, version, errorCorrectionLevel);
    }
    function createCodewords(bitBuffer, version, errorCorrectionLevel) {
      const totalCodewords = Utils.getSymbolTotalCodewords(version);
      const ecTotalCodewords = ECCode.getTotalCodewordsCount(version, errorCorrectionLevel);
      const dataTotalCodewords = totalCodewords - ecTotalCodewords;
      const ecTotalBlocks = ECCode.getBlocksCount(version, errorCorrectionLevel);
      const blocksInGroup2 = totalCodewords % ecTotalBlocks;
      const blocksInGroup1 = ecTotalBlocks - blocksInGroup2;
      const totalCodewordsInGroup1 = Math.floor(totalCodewords / ecTotalBlocks);
      const dataCodewordsInGroup1 = Math.floor(dataTotalCodewords / ecTotalBlocks);
      const dataCodewordsInGroup2 = dataCodewordsInGroup1 + 1;
      const ecCount = totalCodewordsInGroup1 - dataCodewordsInGroup1;
      const rs = new ReedSolomonEncoder(ecCount);
      let offset = 0;
      const dcData = new Array(ecTotalBlocks);
      const ecData = new Array(ecTotalBlocks);
      let maxDataSize = 0;
      const buffer = new Uint8Array(bitBuffer.buffer);
      for (let b = 0; b < ecTotalBlocks; b++) {
        const dataSize = b < blocksInGroup1 ? dataCodewordsInGroup1 : dataCodewordsInGroup2;
        dcData[b] = buffer.slice(offset, offset + dataSize);
        ecData[b] = rs.encode(dcData[b]);
        offset += dataSize;
        maxDataSize = Math.max(maxDataSize, dataSize);
      }
      const data = new Uint8Array(totalCodewords);
      let index = 0;
      let i, r;
      for (i = 0; i < maxDataSize; i++) {
        for (r = 0; r < ecTotalBlocks; r++) {
          if (i < dcData[r].length) {
            data[index++] = dcData[r][i];
          }
        }
      }
      for (i = 0; i < ecCount; i++) {
        for (r = 0; r < ecTotalBlocks; r++) {
          data[index++] = ecData[r][i];
        }
      }
      return data;
    }
    function createSymbol(data, version, errorCorrectionLevel, maskPattern) {
      let segments;
      if (Array.isArray(data)) {
        segments = Segments.fromArray(data);
      } else if (typeof data === "string") {
        let estimatedVersion = version;
        if (!estimatedVersion) {
          const rawSegments = Segments.rawSplit(data);
          estimatedVersion = Version.getBestVersionForData(rawSegments, errorCorrectionLevel);
        }
        segments = Segments.fromString(data, estimatedVersion || 40);
      } else {
        throw new Error("Invalid data");
      }
      const bestVersion = Version.getBestVersionForData(segments, errorCorrectionLevel);
      if (!bestVersion) {
        throw new Error("The amount of data is too big to be stored in a QR Code");
      }
      if (!version) {
        version = bestVersion;
      } else if (version < bestVersion) {
        throw new Error(
          "\nThe chosen QR Code version cannot contain this amount of data.\nMinimum version required to store current data is: " + bestVersion + ".\n"
        );
      }
      const dataBits = createData(version, errorCorrectionLevel, segments);
      const moduleCount = Utils.getSymbolSize(version);
      const modules = new BitMatrix(moduleCount);
      setupFinderPattern(modules, version);
      setupTimingPattern(modules);
      setupAlignmentPattern(modules, version);
      setupFormatInfo(modules, errorCorrectionLevel, 0);
      if (version >= 7) {
        setupVersionInfo(modules, version);
      }
      setupData(modules, dataBits);
      if (isNaN(maskPattern)) {
        maskPattern = MaskPattern.getBestMask(
          modules,
          setupFormatInfo.bind(null, modules, errorCorrectionLevel)
        );
      }
      MaskPattern.applyMask(maskPattern, modules);
      setupFormatInfo(modules, errorCorrectionLevel, maskPattern);
      return {
        modules,
        version,
        errorCorrectionLevel,
        maskPattern,
        segments
      };
    }
    exports.create = function create(data, options) {
      if (typeof data === "undefined" || data === "") {
        throw new Error("No input text");
      }
      let errorCorrectionLevel = ECLevel.M;
      let version;
      let mask;
      if (typeof options !== "undefined") {
        errorCorrectionLevel = ECLevel.from(options.errorCorrectionLevel, ECLevel.M);
        version = Version.from(options.version);
        mask = MaskPattern.from(options.maskPattern);
        if (options.toSJISFunc) {
          Utils.setToSJISFunction(options.toSJISFunc);
        }
      }
      return createSymbol(data, version, errorCorrectionLevel, mask);
    };
  }
});

// node_modules/qrcode/lib/renderer/utils.js
var require_utils2 = __commonJS({
  "node_modules/qrcode/lib/renderer/utils.js"(exports) {
    function hex2rgba(hex) {
      if (typeof hex === "number") {
        hex = hex.toString();
      }
      if (typeof hex !== "string") {
        throw new Error("Color should be defined as hex string");
      }
      let hexCode = hex.slice().replace("#", "").split("");
      if (hexCode.length < 3 || hexCode.length === 5 || hexCode.length > 8) {
        throw new Error("Invalid hex color: " + hex);
      }
      if (hexCode.length === 3 || hexCode.length === 4) {
        hexCode = Array.prototype.concat.apply([], hexCode.map(function(c) {
          return [c, c];
        }));
      }
      if (hexCode.length === 6) hexCode.push("F", "F");
      const hexValue = parseInt(hexCode.join(""), 16);
      return {
        r: hexValue >> 24 & 255,
        g: hexValue >> 16 & 255,
        b: hexValue >> 8 & 255,
        a: hexValue & 255,
        hex: "#" + hexCode.slice(0, 6).join("")
      };
    }
    exports.getOptions = function getOptions(options) {
      if (!options) options = {};
      if (!options.color) options.color = {};
      const margin = typeof options.margin === "undefined" || options.margin === null || options.margin < 0 ? 4 : options.margin;
      const width = options.width && options.width >= 21 ? options.width : void 0;
      const scale = options.scale || 4;
      return {
        width,
        scale: width ? 4 : scale,
        margin,
        color: {
          dark: hex2rgba(options.color.dark || "#000000ff"),
          light: hex2rgba(options.color.light || "#ffffffff")
        },
        type: options.type,
        rendererOpts: options.rendererOpts || {}
      };
    };
    exports.getScale = function getScale(qrSize, opts) {
      return opts.width && opts.width >= qrSize + opts.margin * 2 ? opts.width / (qrSize + opts.margin * 2) : opts.scale;
    };
    exports.getImageWidth = function getImageWidth(qrSize, opts) {
      const scale = exports.getScale(qrSize, opts);
      return Math.floor((qrSize + opts.margin * 2) * scale);
    };
    exports.qrToImageData = function qrToImageData(imgData, qr, opts) {
      const size = qr.modules.size;
      const data = qr.modules.data;
      const scale = exports.getScale(size, opts);
      const symbolSize = Math.floor((size + opts.margin * 2) * scale);
      const scaledMargin = opts.margin * scale;
      const palette = [opts.color.light, opts.color.dark];
      for (let i = 0; i < symbolSize; i++) {
        for (let j = 0; j < symbolSize; j++) {
          let posDst = (i * symbolSize + j) * 4;
          let pxColor = opts.color.light;
          if (i >= scaledMargin && j >= scaledMargin && i < symbolSize - scaledMargin && j < symbolSize - scaledMargin) {
            const iSrc = Math.floor((i - scaledMargin) / scale);
            const jSrc = Math.floor((j - scaledMargin) / scale);
            pxColor = palette[data[iSrc * size + jSrc] ? 1 : 0];
          }
          imgData[posDst++] = pxColor.r;
          imgData[posDst++] = pxColor.g;
          imgData[posDst++] = pxColor.b;
          imgData[posDst] = pxColor.a;
        }
      }
    };
  }
});

// node_modules/qrcode/lib/renderer/canvas.js
var require_canvas = __commonJS({
  "node_modules/qrcode/lib/renderer/canvas.js"(exports) {
    var Utils = require_utils2();
    function clearCanvas(ctx, canvas, size) {
      ctx.clearRect(0, 0, canvas.width, canvas.height);
      if (!canvas.style) canvas.style = {};
      canvas.height = size;
      canvas.width = size;
      canvas.style.height = size + "px";
      canvas.style.width = size + "px";
    }
    function getCanvasElement() {
      try {
        return document.createElement("canvas");
      } catch (e) {
        throw new Error("You need to specify a canvas element");
      }
    }
    exports.render = function render(qrData, canvas, options) {
      let opts = options;
      let canvasEl = canvas;
      if (typeof opts === "undefined" && (!canvas || !canvas.getContext)) {
        opts = canvas;
        canvas = void 0;
      }
      if (!canvas) {
        canvasEl = getCanvasElement();
      }
      opts = Utils.getOptions(opts);
      const size = Utils.getImageWidth(qrData.modules.size, opts);
      const ctx = canvasEl.getContext("2d");
      const image = ctx.createImageData(size, size);
      Utils.qrToImageData(image.data, qrData, opts);
      clearCanvas(ctx, canvasEl, size);
      ctx.putImageData(image, 0, 0);
      return canvasEl;
    };
    exports.renderToDataURL = function renderToDataURL(qrData, canvas, options) {
      let opts = options;
      if (typeof opts === "undefined" && (!canvas || !canvas.getContext)) {
        opts = canvas;
        canvas = void 0;
      }
      if (!opts) opts = {};
      const canvasEl = exports.render(qrData, canvas, opts);
      const type = opts.type || "image/png";
      const rendererOpts = opts.rendererOpts || {};
      return canvasEl.toDataURL(type, rendererOpts.quality);
    };
  }
});

// node_modules/qrcode/lib/renderer/svg-tag.js
var require_svg_tag = __commonJS({
  "node_modules/qrcode/lib/renderer/svg-tag.js"(exports) {
    var Utils = require_utils2();
    function getColorAttrib(color, attrib) {
      const alpha = color.a / 255;
      const str = attrib + '="' + color.hex + '"';
      return alpha < 1 ? str + " " + attrib + '-opacity="' + alpha.toFixed(2).slice(1) + '"' : str;
    }
    function svgCmd(cmd, x, y) {
      let str = cmd + x;
      if (typeof y !== "undefined") str += " " + y;
      return str;
    }
    function qrToPath(data, size, margin) {
      let path = "";
      let moveBy = 0;
      let newRow = false;
      let lineLength = 0;
      for (let i = 0; i < data.length; i++) {
        const col = Math.floor(i % size);
        const row = Math.floor(i / size);
        if (!col && !newRow) newRow = true;
        if (data[i]) {
          lineLength++;
          if (!(i > 0 && col > 0 && data[i - 1])) {
            path += newRow ? svgCmd("M", col + margin, 0.5 + row + margin) : svgCmd("m", moveBy, 0);
            moveBy = 0;
            newRow = false;
          }
          if (!(col + 1 < size && data[i + 1])) {
            path += svgCmd("h", lineLength);
            lineLength = 0;
          }
        } else {
          moveBy++;
        }
      }
      return path;
    }
    exports.render = function render(qrData, options, cb) {
      const opts = Utils.getOptions(options);
      const size = qrData.modules.size;
      const data = qrData.modules.data;
      const qrcodesize = size + opts.margin * 2;
      const bg = !opts.color.light.a ? "" : "<path " + getColorAttrib(opts.color.light, "fill") + ' d="M0 0h' + qrcodesize + "v" + qrcodesize + 'H0z"/>';
      const path = "<path " + getColorAttrib(opts.color.dark, "stroke") + ' d="' + qrToPath(data, size, opts.margin) + '"/>';
      const viewBox = 'viewBox="0 0 ' + qrcodesize + " " + qrcodesize + '"';
      const width = !opts.width ? "" : 'width="' + opts.width + '" height="' + opts.width + '" ';
      const svgTag = '<svg xmlns="http://www.w3.org/2000/svg" ' + width + viewBox + ' shape-rendering="crispEdges">' + bg + path + "</svg>\n";
      if (typeof cb === "function") {
        cb(null, svgTag);
      }
      return svgTag;
    };
  }
});

// node_modules/qrcode/lib/browser.js
var require_browser = __commonJS({
  "node_modules/qrcode/lib/browser.js"(exports) {
    var canPromise = require_can_promise();
    var QRCode2 = require_qrcode();
    var CanvasRenderer = require_canvas();
    var SvgRenderer = require_svg_tag();
    function renderCanvas(renderFunc, canvas, text, opts, cb) {
      const args = [].slice.call(arguments, 1);
      const argsNum = args.length;
      const isLastArgCb = typeof args[argsNum - 1] === "function";
      if (!isLastArgCb && !canPromise()) {
        throw new Error("Callback required as last argument");
      }
      if (isLastArgCb) {
        if (argsNum < 2) {
          throw new Error("Too few arguments provided");
        }
        if (argsNum === 2) {
          cb = text;
          text = canvas;
          canvas = opts = void 0;
        } else if (argsNum === 3) {
          if (canvas.getContext && typeof cb === "undefined") {
            cb = opts;
            opts = void 0;
          } else {
            cb = opts;
            opts = text;
            text = canvas;
            canvas = void 0;
          }
        }
      } else {
        if (argsNum < 1) {
          throw new Error("Too few arguments provided");
        }
        if (argsNum === 1) {
          text = canvas;
          canvas = opts = void 0;
        } else if (argsNum === 2 && !canvas.getContext) {
          opts = text;
          text = canvas;
          canvas = void 0;
        }
        return new Promise(function(resolve, reject) {
          try {
            const data = QRCode2.create(text, opts);
            resolve(renderFunc(data, canvas, opts));
          } catch (e) {
            reject(e);
          }
        });
      }
      try {
        const data = QRCode2.create(text, opts);
        cb(null, renderFunc(data, canvas, opts));
      } catch (e) {
        cb(e);
      }
    }
    exports.create = QRCode2.create;
    exports.toCanvas = renderCanvas.bind(null, CanvasRenderer.render);
    exports.toDataURL = renderCanvas.bind(null, CanvasRenderer.renderToDataURL);
    exports.toString = renderCanvas.bind(null, function(data, _, opts) {
      return SvgRenderer.render(data, opts);
    });
  }
});

// web/static/features/sync/shares-store.js
function stableShareFields(s) {
  const share = s || {};
  return {
    id: share.id,
    status: share.status,
    project_name: share.project_name || "",
    from_name: share.from_name || "",
    folder_path: share.folder_path || ""
  };
}
function canonicalSharesKey(pending) {
  const list = Array.isArray(pending) ? pending : [];
  const rows = list.map(stableShareFields).sort((a, b) => {
    const ai = Number(a.id);
    const bi = Number(b.id);
    if (!Number.isNaN(ai) && !Number.isNaN(bi)) return ai - bi;
    return String(a.id) < String(b.id) ? -1 : 1;
  });
  return JSON.stringify(rows);
}
function sharesEqual(a, b) {
  return canonicalSharesKey(a) === canonicalSharesKey(b);
}
var pendingSharesStore = {
  state: [],
  // pending shares from GET /api/network/shares
  subscribers: [],
  seenIds: /* @__PURE__ */ new Set(),
  // share ids already notified (badge/toast fired)
  primed: false,
  // first poll is the baseline: no badge, no toast
  _lastKey: null,
  // canonical key of the last PUBLISHED payload
  subscribe(fn) {
    if (typeof fn === "function" && !this.subscribers.includes(fn)) this.subscribers.push(fn);
  },
  /**
   * Publish only when the fetched state differs from the last published
   * one. Returns true when subscribers ran, false when the poll was
   * identical and correctly swallowed.
   */
  setShares(pending) {
    const key = canonicalSharesKey(pending);
    if (key === this._lastKey) return false;
    this._lastKey = key;
    this.state = pending || [];
    this.subscribers.forEach((fn) => fn(this.state));
    return true;
  }
};

// web/static/core/api.ts
var API_BASE = "/api";
function isApiError(error) {
  return error && typeof error.status === "number";
}
async function fetchWithTimeout(url, options, timeout) {
  const controller = new AbortController();
  const hasTimeout = Number.isFinite(timeout) && timeout > 0;
  const id = hasTimeout ? setTimeout(() => controller.abort(), timeout) : null;
  if (options.signal) {
    if (options.signal.aborted) controller.abort();
    else options.signal.addEventListener("abort", () => controller.abort(), { once: true });
  }
  try {
    const response = await fetch(url, {
      ...options,
      signal: controller.signal
    });
    return response;
  } finally {
    if (id !== null) clearTimeout(id);
  }
}
async function apiRaw(url, options = {}) {
  const { signal: externalSignal, timeout, ...rest } = options;
  const timeoutMs = typeof timeout === "number" ? timeout : 3e4;
  const controller = new AbortController();
  let timer = null;
  if (timeoutMs > 0) {
    timer = setTimeout(() => controller.abort(), timeoutMs);
  }
  if (externalSignal) {
    if (externalSignal.aborted) controller.abort();
    else externalSignal.addEventListener("abort", () => controller.abort(), { once: true });
  }
  try {
    const method = (options.method || "GET").toUpperCase();
    const redirectDefault = method === "GET" || method === "HEAD" ? void 0 : "manual";
    const response = await fetch(url, {
      credentials: "same-origin",
      ...redirectDefault ? { redirect: redirectDefault } : {},
      ...rest,
      signal: controller.signal,
      headers: { "Content-Type": "application/json", ...options.headers }
    });
    if (response.type === "opaqueredirect") {
      throw new Error("Solicitud rechazada: redirecci\xF3n no seguida.");
    }
    if (response.status === 401) {
      window.location.href = "/gate";
      throw new Error("Sesi\xF3n expirada.");
    }
    return response;
  } finally {
    if (timer !== null) clearTimeout(timer);
  }
}
async function handleResponse(response) {
  const contentType = response.headers.get("content-type");
  const isJson = contentType && contentType.includes("application/json");
  let data = isJson ? await response.json() : await response.text();
  if (!response.ok) {
    if (!isJson && typeof data === "string") {
      const trimmed = data.trim();
      if (trimmed.startsWith("{")) {
        try {
          const parsed = JSON.parse(trimmed);
          if (parsed && typeof parsed === "object") data = parsed;
        } catch {
        }
      }
    }
    const error = new Error(data?.error || (typeof data === "string" && data.trim() ? data.trim() : "") || `HTTP ${response.status}`);
    error.status = response.status;
    error.response = response;
    error.data = data;
    throw error;
  }
  return data;
}
async function apiFetch(path, options = {}) {
  const {
    timeout = 3e4,
    retry = false,
    skipAuth = false,
    headers = {},
    ...fetchOptions
  } = options;
  const url = `${API_BASE}${path}`;
  const defaultHeaders = {
    "Content-Type": "application/json",
    ...headers
  };
  const fetchOpts = {
    ...fetchOptions,
    headers: defaultHeaders,
    credentials: "same-origin"
  };
  let lastError = null;
  const maxRetries = retry === true ? 3 : typeof retry === "number" ? retry : 0;
  for (let attempt = 0; attempt <= maxRetries; attempt++) {
    try {
      const response = await fetchWithTimeout(url, fetchOpts, timeout);
      return await handleResponse(response);
    } catch (error) {
      lastError = error;
      if (isApiError(error) && error.status && error.status >= 400 && error.status < 500 && error.status !== 429) {
        throw error;
      }
      if (error instanceof DOMException && error.name === "AbortError") {
        throw error;
      }
      if (attempt < maxRetries) {
        const delay = Math.min(1e3 * Math.pow(2, attempt), 1e4);
        await new Promise((resolve) => setTimeout(resolve, delay));
      }
    }
  }
  throw lastError;
}
var api = {
  get: (path, options) => apiFetch(path, { ...options, method: "GET" }),
  post: (path, body, options) => apiFetch(path, { ...options, method: "POST", body: JSON.stringify(body) }),
  put: (path, body, options) => apiFetch(path, { ...options, method: "PUT", body: JSON.stringify(body) }),
  patch: (path, body, options) => apiFetch(path, { ...options, method: "PATCH", body: JSON.stringify(body) }),
  delete: (path, options) => apiFetch(path, { ...options, method: "DELETE" }),
  // Form data upload
  postForm: (path, formData, options) => apiFetch(path, {
    ...options,
    method: "POST",
    body: formData,
    headers: {}
    // Let browser set Content-Type with boundary
  })
};
var identityApi = {
  get: () => api.get("/identity"),
  getPublicKey: (userId) => api.get(`/identity/public-key?user_id=${encodeURIComponent(userId)}`)
};
var contactsApi = {
  list: () => api.get("/contacts/"),
  create: (remoteUserId, displayName, tailcatAddr, did, serverUrl, tailcatPort) => api.post("/contacts/", {
    remote_user_id: remoteUserId,
    display_name: displayName,
    tailcat_addr: tailcatAddr,
    ...did ? { did } : {},
    ...serverUrl ? { server_url: serverUrl } : {},
    ...tailcatPort ? { tailcat_port: tailcatPort } : {}
  }),
  update: (contactId, displayName) => api.put(`/contacts/${contactId}/name`, { display_name: displayName }),
  delete: (contactId) => api.delete(`/contacts/?id=${contactId}`),
  getSharedProjects: (contactId) => api.get(`/contacts/${contactId}/shared-projects`)
};
var projectsApi = {
  list: () => api.get("/projects"),
  create: (data) => api.post("/projects", data),
  get: (id) => api.get(`/projects/${id}`),
  update: (id, data) => api.put(`/projects/${id}`, data),
  delete: (id) => api.delete(`/projects/${id}`),
  members: {
    // El servidor registra `/api/projects/members` y lee el proyecto del
    // query string (`project_id`). No se registran rutas con path param
    // (`/api/projects/{id}/members`); usar siempre query string.
    list: (projectId) => api.get(`/projects/members?project_id=${projectId}`)
  },
  invites: {
    list: (projectId) => api.get(`/projects/${projectId}/invites`),
    create: (projectId, data) => api.post(`/projects/${projectId}/invites`, data),
    delete: (projectId, inviteId) => api.delete(`/projects/${projectId}/invites/${inviteId}`)
  },
  pending: (projectId) => api.get(`/projects/${projectId}/pending`),
  persistent: (projectId) => api.get(`/projects/persistent?project_id=${projectId}`),
  transferOwnership: (projectId, newOwnerUserId) => api.post("/projects/transfer-ownership", { project_id: projectId, new_owner_user_id: newOwnerUserId }),
  location: (projectId) => api.get(`/projects/location?project_id=${projectId}`),
  openFolder: (projectId) => api.post("/projects/open-folder", { project_id: projectId }),
  lock: (projectId) => api.post("/projects/lock", { project_id: projectId }),
  forceSync: (projectId) => api.post("/projects/force-sync", { project_id: projectId }),
  quota: (projectId) => api.get(`/projects/quota?project_id=${projectId}`),
  snapshots: {
    create: (projectId, name) => api.post("/projects/snapshot", { project_id: projectId, name }),
    list: (projectId) => api.get(`/projects/snapshots?project_id=${projectId}`),
    restore: (projectId, name) => api.post("/projects/snapshot/restore", { project_id: projectId, name }),
    delete: (projectId, name) => api.post("/projects/snapshot/delete", { project_id: projectId, name })
  }
};
var syncApi = {
  push: (projectId, data) => api.post("/sync/push", { project_id: projectId, ...data }),
  pull: (projectId, data) => api.post("/sync/pull", { project_id: projectId, ...data }),
  file: (projectId, path) => api.get(`/sync/file?project_id=${projectId}&path=${encodeURIComponent(path)}`),
  manifest: (projectId) => api.get(`/sync/manifest?project_id=${projectId}`),
  decide: (projectId, data) => api.post("/sync/decide", { project_id: projectId, ...data }),
  forcePush: (projectId) => api.post("/sync/force-push", { project_id: projectId }),
  pushToServer: (data) => api.post("/sync/push-to-server", data),
  decisionMatrix: (projectId, role, globalProjectId) => api.get(`/sync/decision-matrix?project_id=${projectId}&role=${role}${globalProjectId ? `&global_project_id=${encodeURIComponent(globalProjectId)}` : ""}`),
  upload: {
    init: (data) => api.post("/sync/upload/init", data),
    chunk: (data) => api.post("/sync/upload/chunk", data),
    status: (sessionId) => api.get(`/sync/upload/status?session_id=${sessionId}`),
    complete: (sessionId) => api.post("/sync/upload/complete", { session_id: sessionId })
  }
};
var networkApi = {
  status: () => api.get("/network/status"),
  readiness: () => api.get("/network/readiness"),
  preferredMode: (mode) => mode ? api.post("/network/preferred-mode", { mode }) : api.get("/network/preferred-mode"),
  peers: () => api.get("/network/peers"),
  discovery: () => api.get("/network/discovery"),
  share: (data) => api.post("/network/share", data),
  shares: () => api.get("/network/shares"),
  acceptShare: (data) => api.post("/network/shares/accept", data),
  rejectShare: (data) => api.post("/network/shares/reject", data),
  pair: (data) => api.post("/network/pair", data),
  tls: {
    regenerate: () => api.post("/network/tls/regenerate", {}),
    custom: (cert, key) => api.post("/network/tls/custom", { cert, key }),
    ca: () => api.get("/cert/ca")
  },
  firewall: {
    status: () => api.get("/network/firewall-status"),
    setup: () => api.post("/gate/setup", { action: "firewall" })
  }
};
var remoteProjectsApi = {
  list: () => api.get("/remote-projects"),
  previewJoin: (data) => api.post("/remote-projects/preview-join", data),
  push: (data) => api.post("/remote-projects/push", data),
  pull: (data) => api.post("/remote-projects/pull", data),
  pushStatus: (remoteProjectId) => api.get(`/remote-projects/push/status?remote_project_id=${remoteProjectId}`),
  incoming: (remoteProjectId) => api.get(`/remote-projects/incoming?remote_project_id=${remoteProjectId}`),
  incomingDecide: (data) => api.post("/remote-projects/incoming/decide", data),
  incomingDecideAll: (data) => api.post("/remote-projects/incoming/decide-all", data),
  incomingDiff: (remoteProjectId, changeId) => api.get(`/remote-projects/incoming/diff?remote_project_id=${remoteProjectId}&change_id=${changeId}`),
  registerBridge: (data) => api.post("/remote-projects/bridge-register", data),
  backups: {
    list: (remoteProjectId) => api.get(`/remote-projects/backups?remote_project_id=${remoteProjectId}`),
    restore: (remoteProjectId, backupId) => api.post("/remote-projects/backups/restore", { remote_project_id: remoteProjectId, backup_id: backupId }),
    download: (remoteProjectId, backupId) => api.get(`/remote-projects/backups/download?remote_project_id=${remoteProjectId}&backup_id=${backupId}`),
    delete: (remoteProjectId, backupId) => api.post("/remote-projects/backups/delete", { remote_project_id: remoteProjectId, backup_id: backupId })
  },
  lock: (remoteProjectId) => api.post("/remote-projects/lock", { remote_project_id: remoteProjectId }),
  forceSync: (remoteProjectId) => api.post("/remote-projects/force-sync", { remote_project_id: remoteProjectId })
};
var joinApi = {
  join: (token) => api.post("/project/join", { token }, { skipAuth: true }),
  accept: (token, displayName) => api.post("/project/join/accept", { token, display_name: displayName }, { skipAuth: true })
};
var activityApi = {
  list: (params) => {
    const query = new URLSearchParams();
    if (params?.limit) query.set("limit", params.limit.toString());
    if (params?.offset) query.set("offset", params.offset.toString());
    if (params?.project_id) query.set("project_id", params.project_id.toString());
    return api.get(`/activity?${query.toString()}`);
  },
  markSeen: (activityIds) => api.post("/activity/mark-seen", { activity_ids: activityIds }),
  markAllSeen: () => api.post("/activity/mark-all-seen", {})
};
var userApi = {
  profile: () => api.get("/user/profile"),
  updateProfile: (data) => api.post("/user/profile/update", data)
};
var adminApi = {
  listUsers: () => api.get("/users"),
  createUser: (data) => api.post("/users/create", data),
  updateUser: (data) => api.post("/users/update", data),
  deleteUser: (userId) => api.post("/users/delete", { user_id: userId })
};
var healthApi = {
  check: () => apiFetch("/health", { skipAuth: true }),
  version: () => apiFetch("/version", { skipAuth: true })
};
var trashApi = {
  list: (projectId) => api.get(`/trash?project_id=${projectId}`),
  restore: (id) => api.post("/trash/restore", { id }),
  purge: (id) => api.post("/trash/purge", { id })
};
var exclusionsApi = {
  list: (projectId) => api.get(`/projects/exclusions?project_id=${projectId}`),
  add: (projectId, contentHash, resourcePath, reason) => api.post("/projects/exclusions", { project_id: projectId, content_hash: contentHash, resource_path: resourcePath, reason }),
  delete: (projectId, exclusionId) => api.post("/projects/exclusions/delete", { project_id: projectId, exclusion_id: exclusionId })
};
var knownMembersApi = {
  list: (projectId) => api.get(`/projects/known-members?project_id=${projectId}`)
};
var connectionsApi = {
  list: () => api.get("/projects/connections")
};
var gateApi = {
  status: () => apiFetch("/gate/status", { skipAuth: true }),
  setup: (data) => apiFetch("/gate/setup", { ...data, skipAuth: true }),
  validate: (data) => apiFetch("/gate/validate", { ...data, skipAuth: true }),
  lock: () => api.post("/gate/lock", {})
};

// web/static/core/actions.js
var startedMaps = /* @__PURE__ */ new WeakSet();
function delegateActions(handlers) {
  if (!handlers || typeof handlers.get !== "function") return;
  if (startedMaps.has(handlers)) return;
  startedMaps.add(handlers);
  const dispatch = (ev) => {
    const el = ev.target && ev.target.closest ? ev.target.closest("[data-action]") : null;
    if (!el) return;
    if (ev.type === "click" && el.matches && el.matches('input[type="checkbox"], input[type="radio"]')) return;
    const fn = handlers.get(el.dataset.action);
    if (typeof fn === "function") fn(ev);
  };
  document.addEventListener("click", dispatch);
  document.addEventListener("change", dispatch);
}

// web/static/lib/escape.js
function escapeText(value) {
  return String(value ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}
function escapeAttr(value) {
  return String(value ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&#39;");
}
function escapeHtml(value) {
  return String(value ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&#39;");
}

// web/static/ui/toast.js
var ICONS = {
  success: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><polyline points="20 6 9 17 4 12"/></svg>`,
  error: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>`,
  warning: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>`,
  info: `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg>`
};
var TITLES = {
  success: "\xC9xito",
  error: "Error",
  warning: "Advertencia",
  info: "Informaci\xF3n"
};
function showToast(message, type = "info", title = "", duration = 4e3) {
  const container = document.getElementById("toast-container");
  if (!container) return;
  const resolvedType = ICONS[type] ? type : "info";
  const toast = document.createElement("div");
  toast.className = `toast toast-${resolvedType}`;
  if (resolvedType === "error") {
    toast.setAttribute("role", "alert");
    toast.setAttribute("aria-live", "assertive");
  } else {
    toast.setAttribute("aria-live", "polite");
  }
  toast.innerHTML = `
        <span class="toast-icon" aria-hidden="true">${ICONS[resolvedType]}</span>
        <div class="toast-content">
            <div class="toast-title">${escapeText(title || TITLES[resolvedType])}</div>
            <div class="toast-message">${escapeText(message)}</div>
        </div>
        <button class="toast-close" aria-label="Cerrar" data-action="act_135">\xD7</button>
    `;
  container.appendChild(toast);
  if (duration > 0) {
    setTimeout(() => {
      toast.style.animation = "toast-out 0.3s ease forwards";
      setTimeout(() => toast.remove(), 300);
    }, duration);
  }
}
var showSuccess = (message, title = "", duration = 4e3) => showToast(message, "success", title, duration);
var showError = (message, title = "", duration = 4e3) => showToast(message, "error", title, duration);
var showWarning = (message, title = "", duration = 4e3) => showToast(message, "warning", title, duration);
var showInfo = (message, title = "", duration = 4e3) => showToast(message, "info", title, duration);
function dismissToasts() {
  const container = document.getElementById("toast-container");
  if (!container) return;
  container.querySelectorAll(".toast").forEach((t) => t.remove());
}

// web/static/ui/render-helpers.js
function formatBytes(bytes) {
  if (bytes === 0) return "0 B";
  const k = 1024, sizes = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  return parseFloat((bytes / Math.pow(k, i)).toFixed(2)) + " " + sizes[i];
}
function renderEmptyState(options = {}) {
  const { message = "No hay datos", hint = "", icon = "", action = null, colspan = null } = options;
  let html = '<div class="empty-state">';
  if (icon) html += `<span class="empty-state-icon">${escapeHtml(icon)}</span>`;
  html += `<span>${escapeHtml(message)}</span>`;
  if (hint) html += `<span class="empty-state-hint" style="font-size:var(--fs-sm);font-style:normal;opacity:0.85;max-width:420px;">${escapeHtml(hint)}</span>`;
  if (action) {
    const cls = action.variant === "primary" ? "btn btn-primary" : "btn btn-outline";
    const actionAttr = action.dataAction ? ` data-action="${escapeHtml(action.dataAction)}"` : "";
    html += `<span class="empty-state-action"><button class="${cls}"${actionAttr}>${escapeHtml(action.text)}</button></span>`;
  }
  html += "</div>";
  if (colspan) return `<tr><td colspan="${escapeHtml(colspan)}">${html}</td></tr>`;
  return html;
}
function renderSkeletonTable(rows = 5, cols = 4) {
  let html = "";
  for (let r = 0; r < rows; r++) {
    html += '<tr class="skeleton-table-row">';
    for (let c = 0; c < cols; c++) {
      html += `<td><div class="skeleton skeleton-text" style="width:${60 + Math.random() * 30}%"></div></td>`;
    }
    html += "</tr>";
  }
  return html;
}
function renderSkeletonCards(count = 3) {
  let html = "";
  for (let i = 0; i < count; i++) {
    html += '<div class="dash-card skeleton-card"><div class="skeleton skeleton-text" style="width:70%;height:1.2rem;margin-bottom:var(--space-3);"></div><div class="skeleton skeleton-text" style="width:90%"></div><div class="skeleton skeleton-text" style="width:50%"></div></div>';
  }
  return html;
}
function renderSkeletonList(items = 5) {
  let html = "";
  for (let i = 0; i < items; i++) {
    html += '<div style="padding:var(--space-3) var(--space-4);border-bottom:1px solid var(--border)"><div class="skeleton skeleton-text" style="width:80%"></div><div class="skeleton skeleton-text" style="width:50%"></div></div>';
  }
  return html;
}
function formatLastChecked(iso) {
  if (!iso) return "";
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return "";
  const secs = Math.max(0, Math.floor((Date.now() - t) / 1e3));
  if (secs < 60) return "hace " + secs + " s";
  if (secs < 3600) return "hace " + Math.floor(secs / 60) + " min";
  return "hace " + Math.floor(secs / 3600) + " h";
}
var CONTACT_ACTIVE_THRESHOLD_MINUTES = 5;
function formatContactActivity(lastPingAt) {
  if (!lastPingAt) return { text: "Sin datos", active: false };
  const diffMinutes = Math.floor((Date.now() - new Date(lastPingAt).getTime()) / 6e4);
  if (diffMinutes < CONTACT_ACTIVE_THRESHOLD_MINUTES) return { text: "activo ahora", active: true };
  if (diffMinutes < 60) return { text: `hace ${diffMinutes} min`, active: false };
  const diffHours = Math.floor(diffMinutes / 60);
  if (diffHours < 24) return { text: `hace ${diffHours} h`, active: false };
  return { text: `hace ${Math.floor(diffHours / 24)} d`, active: false };
}
function shortContactDID(did) {
  const d = did || "";
  if (d.length <= 28) return d;
  return d.slice(0, 20) + "\u2026" + d.slice(-6);
}
function shortContactURL(url) {
  const u = url || "";
  if (u.length <= 28) return u;
  return u.slice(0, 20) + "\u2026" + u.slice(-6);
}

// web/static/ui/modal-dropdown.js
var previousActiveElement = null;
function trapFocus(element) {
  previousActiveElement = document.activeElement;
  const focusableSelectors = 'button, [href], input, select, textarea, [tabindex]:not([tabindex="-1"])';
  const focusable = Array.from(element.querySelectorAll(focusableSelectors));
  if (!focusable.length) return;
  const first = focusable[0];
  const last = focusable[focusable.length - 1];
  function handler(e) {
    if (e.key === "Tab") {
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    }
    if (e.key === "Escape") {
      closeModalFromElement(element);
    }
  }
  element._trapHandler = handler;
  element.addEventListener("keydown", handler);
  if (!element.contains(document.activeElement)) {
    try {
      first.focus();
    } catch (e) {
    }
  }
}
function releaseFocusTrap(element) {
  if (element && element._trapHandler) {
    element.removeEventListener("keydown", element._trapHandler);
    element._trapHandler = null;
  }
}
function restoreFocus() {
  if (previousActiveElement && typeof previousActiveElement.focus === "function") {
    try {
      previousActiveElement.focus();
    } catch (e) {
    }
  }
  previousActiveElement = null;
}
function closeModalFromElement(modal) {
  releaseFocusTrap(modal);
  modal.classList.remove("active");
  const content = modal.querySelector ? modal.querySelector(".modal-content") : modal;
  const triggerId = (content || modal).dataset && (content || modal).dataset.triggerId;
  if (triggerId) {
    const trigger = document.getElementById(triggerId);
    if (trigger) {
      trigger.focus();
      return;
    }
  }
  restoreFocus();
}
function closeModal(id) {
  const modal = document.getElementById(id);
  if (!modal) return;
  closeModalFromElement(modal);
}
function toggleDropdown(id) {
  const container = document.getElementById(id);
  if (!container) return;
  const menu = container.querySelector(".dropdown-menu[popover]") || container.querySelector(".dropdown-menu");
  if (!menu || typeof menu.showPopover !== "function") return;
  const trigger = container.querySelector('[aria-controls="' + menu.id + '"]');
  const opening = !menu.matches(":popover-open");
  document.querySelectorAll(".dropdown-menu[popover]:popover-open").forEach((m) => {
    if (m !== menu) m.hidePopover();
  });
  if (opening) {
    if (trigger) menu.showPopover({ source: trigger });
    else menu.showPopover();
    if (trigger) trigger.setAttribute("aria-expanded", "true");
    if (id === "new-project-dropdown") syncMenuConnectionState();
  } else {
    menu.hidePopover();
    if (trigger) trigger.setAttribute("aria-expanded", "false");
  }
}
function setupDropdowns() {
  document.querySelectorAll(".dropdown-menu[popover]").forEach((menu) => {
    const trigger = document.querySelector('[aria-controls="' + menu.id + '"]');
    if (!trigger) return;
    menu.addEventListener("beforetoggle", (e) => {
      if (e.newState === "open") trigger.setAttribute("aria-expanded", "true");
    });
    menu.addEventListener("toggle", (e) => {
      if (e.newState === "closed") {
        trigger.setAttribute("aria-expanded", "false");
        trigger.focus();
      }
    });
  });
}
function syncMenuConnectionState() {
  const menuState = document.getElementById("menu-connection-state");
  const topText = document.getElementById("topbar-net-status-text");
  if (!menuState || !topText) return;
  menuState.textContent = topText.textContent;
}
function closeDropdown(id) {
  const container = document.getElementById(id);
  if (!container) return;
  const menu = container.querySelector(".dropdown-menu[popover]") || container.querySelector(".dropdown-menu");
  if (menu && typeof menu.hidePopover === "function" && menu.matches(":popover-open")) {
    menu.hidePopover();
  }
}
document.addEventListener("click", (e) => {
  if (!e.target.closest(".dropdown")) {
    document.querySelectorAll(".dropdown-menu[popover]:popover-open").forEach((m) => m.hidePopover());
  }
});

// web/static/features/shell/app-state.js
var currentProject = null;
function setCurrentProject(v) {
  currentProject = v;
}
var filesCurrentPath = "/";
function setFilesCurrentPath(v) {
  filesCurrentPath = v;
}
var currentUser = null;
function setCurrentUser(v) {
  currentUser = v;
}
var serverMode = false;
function setServerModeState(v) {
  serverMode = v;
}
var serverModeKnown = false;
function setServerModeKnownState(v) {
  serverModeKnown = v;
}
var dashboardProjectsCache = [];
function setDashboardProjectsCache(v) {
  dashboardProjectsCache = v;
}
var lastContactsCache = [];
function setLastContactsCache(v) {
  lastContactsCache = v;
}
var lastConnectionsCache = /* @__PURE__ */ new Map();
function setLastConnectionsCache(v) {
  lastConnectionsCache = v;
}

// web/static/ui/dialogs.js
var PromptModal = {
  _resolve: null,
  _overlay: null,
  _triggerId: null,
  show(message, options = {}) {
    return new Promise((resolve) => {
      const { title = "Entrada requerida", placeholder = "", defaultValue = "", confirmText = "Aceptar", cancelText = "Cancelar", inputType = "text" } = options;
      this.hide();
      const active = document.activeElement;
      if (active && active.id) this._triggerId = active.id;
      else this._triggerId = null;
      this._resolve = resolve;
      this._overlay = document.createElement("div");
      this._overlay.className = "modal";
      this._overlay.style.zIndex = "200";
      this._overlay.setAttribute("role", "dialog");
      this._overlay.setAttribute("aria-modal", "true");
      this._overlay.setAttribute("aria-labelledby", "prompt-title");
      const contentEl = document.createElement("div");
      contentEl.className = "modal-content";
      contentEl.innerHTML = `
                <h3 id="prompt-title">${escapeHtml(message)}</h3>
                <div class="form-group" style="margin-top:var(--space-4);">
                    <input type="${inputType}" id="prompt-input" class="w-full" placeholder="${escapeHtml(placeholder)}" value="${escapeHtml(defaultValue)}" autocomplete="off">
                </div>
                <div class="modal-actions">
                    <button class="btn btn-secondary" data-action="cancel">${escapeHtml(cancelText)}</button>
                    <button class="btn btn-primary" data-action="confirm">${escapeHtml(confirmText)}</button>
                </div>
            `;
      this._overlay.appendChild(contentEl);
      const confirmBtn = this._overlay.querySelector('[data-action="confirm"]');
      const cancelBtn = this._overlay.querySelector('[data-action="cancel"]');
      confirmBtn.addEventListener("click", () => {
        const val = this._overlay.querySelector("#prompt-input").value;
        this.hide(val);
      });
      cancelBtn.addEventListener("click", () => this.hide(null));
      this._overlay.addEventListener("click", (e) => {
        if (e.target === this._overlay) this.hide(null);
      });
      document.body.appendChild(this._overlay);
      requestAnimationFrame(() => this._overlay.classList.add("active"));
      const input = this._overlay.querySelector("#prompt-input");
      input.focus();
      input.select();
      input.addEventListener("keydown", (e) => {
        if (e.key === "Enter") confirmBtn.click();
        if (e.key === "Escape") this.hide(null);
      });
      trapFocus(this._overlay);
    });
  },
  hide(result2) {
    if (this._overlay) {
      releaseFocusTrap(this._overlay);
      this._overlay.classList.remove("active");
      const overlay = this._overlay;
      setTimeout(() => overlay.remove(), 150);
      this._overlay = null;
    }
    if (this._triggerId) {
      const trigger = document.getElementById(this._triggerId);
      if (trigger) trigger.focus();
      this._triggerId = null;
    }
    if (this._resolve) {
      this._resolve(result2 !== void 0 ? result2 : null);
      this._resolve = null;
    }
  }
};
var ConfirmationModal = {
  _resolve: null,
  _overlay: null,
  _triggerId: null,
  show(message, options = {}) {
    return new Promise((resolve) => {
      const { title = "Confirmar", confirmText = "Confirmar", cancelText = "Cancelar", variant = "danger", requireInput, inputPlaceholder } = options;
      this.hide();
      const active = document.activeElement;
      if (active && active.id) this._triggerId = active.id;
      else this._triggerId = null;
      this._resolve = resolve;
      this._overlay = document.createElement("div");
      this._overlay.className = "modal";
      this._overlay.style.zIndex = "200";
      this._overlay.setAttribute("role", "dialog");
      this._overlay.setAttribute("aria-modal", "true");
      this._overlay.setAttribute("aria-labelledby", "confirm-title");
      const titleEl = document.createElement("div");
      titleEl.className = "modal-content";
      let inputHtml = "";
      if (requireInput) {
        inputHtml = `
                    <div class="form-group" style="margin-top:var(--space-4);">
                        <input type="text" id="confirm-input" class="w-full" placeholder="${escapeHtml(inputPlaceholder || "")}" autocomplete="off" aria-describedby="confirm-input-hint">
                        <p id="confirm-input-hint" class="text-secondary text-xs mt-1">Debes escribir exactamente "${escapeHtml(requireInput)}" para confirmar</p>
                    </div>
                `;
      }
      titleEl.innerHTML = `
                <h3 id="confirm-title">${escapeHtml(title)}</h3>
                <p style="color:var(--text-secondary);margin:var(--space-4) 0;">${escapeHtml(message)}</p>
                ${inputHtml}
                <div class="modal-actions">
                    <button class="btn btn-secondary" data-action="cancel">${escapeHtml(cancelText)}</button>
                    <button class="btn btn-${variant}" data-action="confirm" ${requireInput ? "disabled" : ""}>${escapeHtml(confirmText)}</button>
                </div>
            `;
      this._overlay.appendChild(titleEl);
      const confirmBtn = this._overlay.querySelector('[data-action="confirm"]');
      const cancelBtn = this._overlay.querySelector('[data-action="cancel"]');
      if (!confirmBtn || !cancelBtn) {
        this._overlay = null;
        this._resolve(false);
        this._resolve = null;
        showToast("El modal de confirmaci\xF3n fall\xF3 al renderizar", "error");
        return;
      }
      if (requireInput) {
        const input = this._overlay.querySelector("#confirm-input");
        input.addEventListener("input", () => {
          confirmBtn.disabled = input.value !== requireInput;
        });
        input.addEventListener("keydown", (e) => {
          if (e.key === "Enter" && !confirmBtn.disabled) confirmBtn.click();
          if (e.key === "Escape") this.hide(false);
        });
      }
      confirmBtn.addEventListener("click", () => this.hide(true));
      cancelBtn.addEventListener("click", () => this.hide(false));
      this._overlay.addEventListener("click", (e) => {
        if (e.target === this._overlay) this.hide(false);
      });
      document.body.appendChild(this._overlay);
      requestAnimationFrame(() => {
        if (this._overlay) this._overlay.classList.add("active");
      });
      this._overlay._confirmTimer = setTimeout(() => {
        if (this._resolve) {
          showToast("El modal de confirmaci\xF3n no obtuvo respuesta; se cancel\xF3.", "warning");
          this.hide(false);
        }
      }, 15e3);
      if (requireInput) {
        const input = this._overlay.querySelector("#confirm-input");
        input.focus();
      } else {
        confirmBtn.focus();
      }
      trapFocus(this._overlay);
    });
  },
  hide(result2) {
    if (this._overlay) {
      if (this._overlay._confirmTimer) {
        clearTimeout(this._overlay._confirmTimer);
        this._overlay._confirmTimer = null;
      }
      releaseFocusTrap(this._overlay);
      this._overlay.classList.remove("active");
      const overlay = this._overlay;
      setTimeout(() => overlay.remove(), 150);
      this._overlay = null;
    }
    if (this._triggerId) {
      const trigger = document.getElementById(this._triggerId);
      if (trigger) trigger.focus();
      this._triggerId = null;
    }
    if (this._resolve) {
      this._resolve(!!result2);
      this._resolve = null;
    }
  }
};

// web/static/core/clipboard.ts
function copyToClipboard(text) {
  if (!navigator.clipboard || typeof navigator.clipboard.writeText !== "function") {
    return Promise.reject(new Error("Portapapeles no disponible"));
  }
  return navigator.clipboard.writeText(text);
}

// web/static/features/auth/auth-session.js
function checkAuth() {
  setCurrentUser({ id: 1, username: "Operador" });
  fetch("/api/user/profile", { credentials: "same-origin" }).then((r) => r.ok ? r.json() : null).then((data) => {
    if (data && data.id) {
      setCurrentUser({
        id: data.id,
        username: data.username,
        display_name: data.display_name || data.visible_name || data.username
      });
      updateUserDisplay();
    }
  }).catch(() => {
  });
  updateUserDisplay();
  return true;
}
function logout() {
  lock();
}
async function lock() {
  try {
    await fetch("/api/gate/lock", { method: "POST", credentials: "same-origin" });
  } catch (e) {
  }
  localStorage.removeItem("user");
  setCurrentUser(null);
  location.href = "/gate";
}
function getAuthHeader() {
  return {};
}
function updateUserDisplay() {
  const avatar = document.getElementById("user-avatar");
  const name = document.getElementById("user-name");
  if (currentUser) {
    avatar.textContent = (currentUser.username || "?").charAt(0).toUpperCase();
    name.textContent = currentUser.display_name || currentUser.username;
  }
  const mobileAvatar = document.getElementById("mobile-user-avatar");
  if (mobileAvatar) mobileAvatar.textContent = avatar.textContent;
}

// web/static/features/sync/sync-toast-setting.js
function parseSilencedResponse(data) {
  if (!data) return false;
  if (data.silenced === true) return true;
  const v = data.value;
  if (typeof v === "string") {
    return v === "1" || v.toLowerCase() === "true";
  }
  if (typeof v === "boolean") return v === true;
  return false;
}
function buildSilencedBody(enabled) {
  if (typeof enabled === "string") {
    return { silenced: enabled === "1" || enabled.toLowerCase() === "true" };
  }
  return { silenced: !!enabled };
}
function mergeSilencedState(current, response) {
  return parseSilencedResponse(response);
}

// web/static/features/sync/sync-toast.js
var TTL_MS = 5e3;
var serverMode2 = false;
var silenced = false;
var seen = /* @__PURE__ */ new Set();
function setServerMode(value) {
  serverMode2 = !!value;
}
function isSyncToastSilenced() {
  return silenced;
}
function setSyncToastSilenced(value) {
  silenced = !!value;
}
function showSyncCompletedToast(operation, projectId) {
  if (serverMode2 && silenced) return false;
  const key = `${operation}:${projectId}`;
  if (seen.has(key)) return false;
  seen.add(key);
  setTimeout(() => seen.delete(key), TTL_MS);
  const msg = "Sincronizaci\xF3n completada";
  try {
    if (typeof document !== "undefined") {
      document.dispatchEvent(new CustomEvent("espejo:toast", { detail: { type: "success", message: msg } }));
    }
  } catch {
  }
  return true;
}
function _resetSyncToastForTests() {
  seen.clear();
  silenced = false;
  serverMode2 = false;
}

// web/static/features/projects/extension-rules-settings.js
var EXTENSION_RULES_ENDPOINT = "/api/settings/extension-rules";
var APP_RULES = ["persistent", "project"];
var APP_RULE_LABELS = {
  persistent: "Persistente",
  project: "Proyecto"
};
var VALID_EXT = /^\.[A-Za-z0-9_-]{1,15}$/;
function normalizeExt(raw) {
  const value = String(raw || "").trim().toLowerCase();
  return VALID_EXT.test(value) ? value : null;
}
function normalizeAppRule(raw) {
  return APP_RULES.includes(raw) ? raw : null;
}
function parseRulesResponse(data) {
  const source = data && data.rules || data || {};
  const rules = {};
  Object.keys(source).forEach((rawExt) => {
    const rule = normalizeAppRule(source[rawExt]);
    const ext = normalizeExt(rawExt);
    if (rule && ext) rules[ext] = rule;
  });
  return rules;
}
function buildRulesBody(rules) {
  return { rules: parseRulesResponse(rules) };
}
function escapeHtml2(value) {
  const div = document.createElement("div");
  div.textContent = String(value ?? "");
  return div.innerHTML;
}
function extensionRulesControlHtml(rules = {}) {
  const entries = parseRulesResponse(rules);
  const rows = Object.keys(entries).sort().map((ext) => `
        <li class="u-flex u-items-center u-gap-2" data-app-ext="${escapeHtml2(ext)}">
            <code>${escapeHtml2(ext)}</code>
            <span class="text-secondary">${escapeHtml2(APP_RULE_LABELS[entries[ext]])}</span>
            <button type="button" class="btn btn-secondary btn-sm" data-app-rule-remove="${escapeHtml2(ext)}" title="Quitar regla de ${escapeHtml2(ext)}">Quitar</button>
        </li>`).join("");
  return `<div class="net-status-block" id="app-extension-rules-block">
    <div class="net-status-row"><span class="net-status-label">Reglas por extensi\xF3n (aplicaci\xF3n)</span></div>
    <div class="net-status-detail u-flex-wrap u-gap-2">
        <input id="app-rule-ext" class="rounded border bg-bg text-sm u-p-2 u-min-w-120" placeholder=".MP4" aria-label="Extensi\xF3n (por ejemplo .MP4)" maxlength="16">
        <select id="app-rule-value" class="rounded border bg-bg text-sm u-p-2" aria-label="Regla">
            ${APP_RULES.map((rule) => `<option value="${rule}">${APP_RULE_LABELS[rule]}</option>`).join("")}
        </select>
        <button type="button" id="app-rule-add" class="btn btn-primary btn-sm">A\xF1adir regla</button>
    </div>
    <ul class="u-list-none u-p-0 mt-2" id="app-rules-list">${rows || '<li class="text-secondary">Sin reglas globales</li>'}</ul>
    <p class="text-secondary text-xs mt-1">Ejemplo: <code>.MP4</code> \u2192 Persistente hace que todos los v\xEDdeos de esa extensi\xF3n se guarden como recursos persistentes; Proyecto los trata como archivos del proyecto. Puedes sobreescribirlo archivo por archivo en el proyecto.</p>
</div>`;
}
function createExtensionRulesController({ root, api: api2, onSaved, onError, initial = {} }) {
  let confirmed = parseRulesResponse(initial);
  function paint(rules) {
    confirmed = parseRulesResponse(rules);
    const list = root && root.querySelector("#app-rules-list");
    if (!list) return;
    const entries = Object.keys(confirmed).sort();
    list.innerHTML = entries.length ? entries.map((ext) => `
                <li class="u-flex u-items-center u-gap-2" data-app-ext="${escapeHtml2(ext)}">
                    <code>${escapeHtml2(ext)}</code>
                    <span class="text-secondary">${escapeHtml2(APP_RULE_LABELS[confirmed[ext]])}</span>
                    <button type="button" class="btn btn-secondary btn-sm" data-app-rule-remove="${escapeHtml2(ext)}" title="Quitar regla de ${escapeHtml2(ext)}">Quitar</button>
                </li>`).join("") : '<li class="text-secondary">Sin reglas globales</li>';
  }
  async function save(next) {
    try {
      const resp = await api2(EXTENSION_RULES_ENDPOINT, {
        method: "POST",
        body: JSON.stringify(buildRulesBody(next))
      });
      if (!resp || !resp.ok) {
        paint(confirmed);
        if (onError) onError("save");
        return null;
      }
      paint(parseRulesResponse(await resp.json()));
      if (onSaved) onSaved();
      return confirmed;
    } catch (e) {
      paint(confirmed);
      if (onError) onError("save");
      return null;
    }
  }
  return {
    async load() {
      try {
        const resp = await api2(EXTENSION_RULES_ENDPOINT);
        if (!resp || !resp.ok) return confirmed;
        paint(parseRulesResponse(await resp.json()));
        return confirmed;
      } catch (e) {
        if (onError) onError("load");
        return confirmed;
      }
    },
    add(rawExt, rawRule) {
      const ext = normalizeExt(rawExt);
      const rule = normalizeAppRule(rawRule);
      if (!ext || !rule) {
        if (onError) onError("invalid");
        return Promise.resolve(null);
      }
      const next = { ...confirmed, [ext]: rule };
      return save(next);
    },
    remove(ext) {
      const next = { ...confirmed };
      delete next[normalizeExt(ext) || ext];
      return save(next);
    },
    get confirmed() {
      return confirmed;
    }
  };
}

// web/static/features/users/contact-name.js
function isUsernameShaped(name) {
  const n = (name || "").trim();
  if (n === "operator") return true;
  return /^collab_\d+_\d+$/.test(n) || /^hosted_\d+$/.test(n);
}
function isDIDShaped(name) {
  return /^did:ed25519:.+/.test((name || "").trim());
}
function displayContactName(c) {
  const raw = (c && c.display_name || "").trim();
  if (raw && !isUsernameShaped(raw) && !isDIDShaped(raw)) return raw;
  const legacy = (c && c.username || "").trim();
  if (legacy && !isUsernameShaped(legacy) && !isDIDShaped(legacy)) return legacy;
  return "Contacto sin nombre";
}

// web/static/features/server/contact-state.js
function isAcceptedContact(contact) {
  const v = contact && contact.verified_at;
  return typeof v === "string" ? v.trim() !== "" : !!v;
}
function contactStateLabel(contact) {
  return isAcceptedContact(contact) ? "\u25CF Aceptado" : "\u25CB Pendiente";
}
function contactTypeLabel(contact) {
  return isAcceptedContact(contact) ? "Usuario aceptado" : "Solicitud pendiente";
}
function contactDetailStateLabel(contact) {
  return isAcceptedContact(contact) ? "Verificado/Aceptado" : "Pendiente";
}

// web/static/features/server/connections-source.js
function selectConnectionContacts(contacts) {
  if (!Array.isArray(contacts)) return [];
  return contacts.filter((c) => c && typeof c.id === "number" && c.id > 0);
}
function buildPeerAddress(peer) {
  if (!peer) return "";
  const host = (peer.hostname || peer.ip || "").trim();
  if (!host) return "";
  const port = peer.port ? ":" + peer.port : "";
  return host + port;
}
function countSharedProjects(shared) {
  if (!shared) return 0;
  const a = Array.isArray(shared.their_projects_where_i_collaborate) ? shared.their_projects_where_i_collaborate.length : 0;
  const b = Array.isArray(shared.my_projects_where_they_collaborate) ? shared.my_projects_where_they_collaborate.length : 0;
  return a + b;
}
function contactIdentityKey(contact) {
  if (!contact) return null;
  const tc = String(contact.tailcat_addr || "").trim();
  if (tc) return tc;
  const did = String(contact.did || "").trim();
  if (did) return did;
  return null;
}
function buildContactSharedModel(contact, shared) {
  if (!contact || !isAcceptedContact(contact)) return null;
  const identity = contactIdentityKey(contact);
  const keyPrefix = identity || `contact:${contact.id}`;
  const seen2 = /* @__PURE__ */ new Set();
  const projects = [];
  const append = (list) => {
    (Array.isArray(list) ? list : []).forEach((p) => {
      if (!p) return;
      const key = `${p.id != null ? p.id : p.name}|${keyPrefix}`;
      if (seen2.has(key)) return;
      seen2.add(key);
      projects.push(p);
    });
  };
  append(shared && shared.their_projects_where_i_collaborate);
  append(shared && shared.my_projects_where_they_collaborate);
  return {
    peerKey: keyPrefix,
    contactId: contact.id,
    displayName: displayContactName(contact),
    hostedCount: projects.length,
    projects,
    hasProjects: projects.length > 0,
    isServer: (contact.kind || "") === "server",
    isPending: false
  };
}
function buildConnectionCardModel(contact, shared, connection, peer, nameFor) {
  const isOwnerContact = !!contact.did && (!!shared?.owner_contact || !!connection?.is_owner);
  const hasServerURL = !!contact.server_url;
  const peerAddress = buildPeerAddress(peer);
  const sharedProjectCount = countSharedProjects(shared);
  const sharedModel = buildContactSharedModel(contact, shared);
  const connectionLastActivity = connection && connection.last_activity ? new Date(connection.last_activity) : null;
  return {
    id: contact.id,
    displayName: nameFor ? nameFor(contact) : String(contact.display_name || contact.username || ""),
    hasServerURL,
    isOwnerContact,
    peerAddress,
    sharedProjectCount,
    // Deduped identity count; distinct from the raw two-direction sum.
    hostedCount: sharedModel ? sharedModel.hostedCount : 0,
    sharedIdentityKey: sharedModel ? sharedModel.peerKey : null,
    hasSharedProjects: !!(sharedModel && sharedModel.hasProjects),
    isServerContact: (contact.kind || "") === "server",
    isPendingContact: !isAcceptedContact(contact),
    lastActivity: connectionLastActivity,
    peer
  };
}
function buildConnectionsViewModel({ contacts, sharedByContactId, connectionsByUserId, peersByDid, peerByContactId, nameFor }) {
  const selected = selectConnectionContacts(contacts);
  return selected.map((contact) => {
    const shared = sharedByContactId ? sharedByContactId.get(contact.id) : void 0;
    const connection = connectionsByUserId ? connectionsByUserId.get(contact.id) : void 0;
    let peer = void 0;
    if (contact.did && peersByDid) peer = peersByDid.get(contact.did);
    if (!peer && peerByContactId) peer = peerByContactId.get(contact.id);
    return buildConnectionCardModel(contact, shared, connection, peer, nameFor);
  });
}
var PRESENCE_WINDOW_MS = 5 * 60 * 1e3;
function presenceStateFor(lastSeenIso, nowMs, windowMs) {
  if (!lastSeenIso) return { state: "nunca", lastSeen: null };
  const t = Date.parse(lastSeenIso);
  if (Number.isNaN(t)) return { state: "nunca", lastSeen: null };
  return {
    state: nowMs - t <= windowMs ? "alcanzable" : "sin-senal",
    lastSeen: new Date(t)
  };
}
function findContactForRemoteProject(rp, contacts) {
  const list = Array.isArray(contacts) ? contacts : [];
  const contactId = rp.contact_id != null ? rp.contact_id : rp.contactId != null ? rp.contactId : rp.contactID;
  if (contactId != null) {
    const byId = list.find((c) => c && c.id === contactId);
    if (byId) return byId;
  }
  const tc = String(rp.tailcat_addr || "").trim();
  if (tc) {
    const byTc = list.find((c) => c && String(c.tailcat_addr || "").trim() === tc);
    if (byTc) return byTc;
  }
  const did = String(rp.owner_did || "").trim();
  if (did) {
    const byDid = list.find((c) => c && String(c.did || "").trim() === did);
    if (byDid) return byDid;
  }
  return null;
}
function collaboratorIdentityKey(rp, contact, index) {
  const tc = String(rp.tailcat_addr || "").trim();
  if (tc) return tc;
  const did = String(rp.owner_did || "").trim();
  if (did) return did;
  if (contact) {
    const cTc = String(contact.tailcat_addr || "").trim();
    if (cTc) return cTc;
    const cDid = String(contact.did || "").trim();
    if (cDid) return cDid;
  }
  return rp.id != null ? `remote:${rp.id}` : `row:${index}`;
}
function buildCollaboratorModel(contacts, remoteProjects, nowMs, windowMs, sharedByContactId) {
  const byPeer = /* @__PURE__ */ new Map();
  (remoteProjects || []).forEach((rp, index) => {
    if (!rp || rp.revoked_at) return;
    const contact = findContactForRemoteProject(rp, contacts);
    if (contact && !isAcceptedContact(contact)) return;
    const key = collaboratorIdentityKey(rp, contact, index);
    const prev = byPeer.get(key) || {
      projects: [],
      lastSeenMs: -Infinity,
      tailcatAddr: "",
      contact: null
    };
    prev.projects.push(rp);
    if (rp.last_seen_at) {
      const t = Date.parse(rp.last_seen_at);
      if (!Number.isNaN(t) && t > prev.lastSeenMs) prev.lastSeenMs = t;
    }
    if (rp.tailcat_addr) prev.tailcatAddr = rp.tailcat_addr;
    if (contact) prev.contact = contact;
    byPeer.set(key, prev);
  });
  const models = [...byPeer.entries()].map(([key, v]) => {
    const contact = v.contact;
    const lastSeenIso = v.lastSeenMs === -Infinity ? null : new Date(v.lastSeenMs).toISOString();
    return {
      peerKey: key,
      contactId: contact ? contact.id : null,
      displayName: contact ? displayContactName(contact) : "",
      hostedCount: v.projects.length,
      projects: v.projects,
      presence: presenceStateFor(lastSeenIso, nowMs, windowMs)
    };
  });
  const knownKeys = new Set(models.map((m) => m.peerKey));
  const sharedEntries = sharedByContactId instanceof Map ? [...sharedByContactId.entries()] : [];
  sharedEntries.forEach(([id, shared]) => {
    const contact = (Array.isArray(contacts) ? contacts : []).find((c) => c && c.id === id);
    const sm = buildContactSharedModel(contact, shared);
    if (!sm || knownKeys.has(sm.peerKey)) return;
    knownKeys.add(sm.peerKey);
    models.push({
      peerKey: sm.peerKey,
      contactId: sm.contactId,
      displayName: sm.displayName,
      hostedCount: sm.hostedCount,
      projects: sm.projects,
      presence: presenceStateFor(null, nowMs, windowMs)
    });
  });
  return models;
}
function isServerContact(contact, remoteProjects) {
  if (!contact || !Array.isArray(remoteProjects)) return false;
  return remoteProjects.some((rp) => {
    if (!rp || rp.revoked_at) return false;
    const cTc = String(contact.tailcat_addr || "").trim();
    const rTc = String(rp.tailcat_addr || "").trim();
    if (cTc && rTc && cTc === rTc) return true;
    if (contact.id != null && (rp.contact_id === contact.id || rp.contactId === contact.id || rp.contactID === contact.id)) return true;
    return false;
  });
}

// web/static/ui/dashboard-state.js
function detailKey(el, index) {
  const card = el.closest("[data-project-id], [data-contact-id], [data-peer-key]");
  if (card) {
    if (card.dataset.projectId) return "p:" + card.dataset.projectId;
    if (card.dataset.contactId) return "c:" + card.dataset.contactId;
    if (card.dataset.peerKey) return "k:" + card.dataset.peerKey;
  }
  return "i:" + index;
}
function captureDashboardDetails(root) {
  if (!root || typeof root.querySelectorAll !== "function") return [];
  return Array.from(root.querySelectorAll("details")).map((el, i) => ({
    key: detailKey(el, i),
    open: el.open === true
  }));
}
function restoreDashboardDetails(root, snapshot) {
  if (!root || typeof root.querySelectorAll !== "function" || !Array.isArray(snapshot)) return;
  const byKey = new Map(snapshot.map((s) => [s.key, s.open]));
  Array.from(root.querySelectorAll("details")).forEach((el, i) => {
    const open = byKey.get(detailKey(el, i));
    if (open !== void 0) el.open = open;
  });
}
function hasActiveInlineEdit(root) {
  if (!root || typeof root.contains !== "function") return false;
  const doc = root.ownerDocument || (typeof document !== "undefined" ? document : null);
  const active = doc && doc.activeElement;
  if (!active || !root.contains(active)) return false;
  const editable = typeof active.matches === "function" && active.matches('input:not([readonly]), textarea:not([readonly]), [contenteditable="true"]');
  return Boolean(editable);
}

// web/static/ui/modal.js
var openModals = [];
function createModalElement(options) {
  const modal = document.createElement("dialog");
  const modalId = "modal-" + Date.now() + "-" + Math.random().toString(36).slice(2);
  const titleId = `${modalId}-title`;
  modal.className = "modal";
  modal.setAttribute("aria-labelledby", titleId);
  const sizeClass = options.size ? `modal-${options.size}` : "modal-md";
  modal.innerHTML = `
		<div class="modal-content ${sizeClass}" role="document">
			<div class="modal-header">
				<h3 id="${titleId}" class="modal-title">${escapeHtml(options.title)}</h3>
				<button type="button" class="modal-close" aria-label="Cerrar">\u2715</button>
			</div>
			<div class="modal-body"></div>
			<div class="modal-footer"></div>
		</div>
	`;
  const body = modal.querySelector(".modal-body");
  if (typeof options.content === "string") {
    body.innerHTML = options.content;
  } else {
    body.appendChild(options.content);
  }
  const footer = modal.querySelector(".modal-footer");
  if (options.actions && options.actions.length > 0) {
    for (const action of options.actions) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = `btn btn-${action.variant}`;
      btn.textContent = action.label;
      btn.addEventListener("click", () => {
        action.onClick();
      });
      footer.appendChild(btn);
    }
  }
  if ("closedby" in modal) modal.setAttribute("closedby", "any");
  modal.addEventListener("click", (e) => {
    if (e.target === modal) removeModal(modal, true);
  });
  modal.querySelector(".modal-close")?.addEventListener("click", () => removeModal(modal, true));
  const handle = {
    userOnClose: options.onClose,
    notifyClose: true,
    cleaned: false,
    // Escape fires `cancel` before `close`. Keep the user-close default in
    // case a platform closes without emitting `close` only after `cancel`.
    cancel: () => {
      handle.notifyClose = true;
    },
    closeEvent: () => finalizeModal(modal)
  };
  modal.__handle = handle;
  modal.addEventListener("cancel", handle.cancel);
  modal.addEventListener("close", handle.closeEvent);
  openModals.push({ id: modalId, close: () => removeModal(modal, true), modal });
  return modal;
}
function finalizeModal(modal) {
  const handle = modal.__handle;
  if (!handle || handle.cleaned) return;
  handle.cleaned = true;
  modal.removeEventListener("cancel", handle.cancel);
  modal.removeEventListener("close", handle.closeEvent);
  if (modal.parentNode) modal.remove();
  const idx = openModals.findIndex((m) => m.modal === modal);
  if (idx >= 0) openModals.splice(idx, 1);
  if (handle.notifyClose && typeof handle.userOnClose === "function") handle.userOnClose();
}
function removeModal(modal, notifyClose) {
  const handle = modal.__handle;
  if (handle) handle.notifyClose = notifyClose;
  if (modal.open) {
    modal.close();
  } else {
    finalizeModal(modal);
  }
}
var closeModal2 = (modal) => {
  const target = modal || openModals[openModals.length - 1]?.modal;
  if (target) removeModal(target, false);
};
function openModal(options) {
  const modal = createModalElement(options);
  document.body.appendChild(modal);
  modal.showModal();
  const firstFocusable = modal.querySelector(
    '.modal-content button, .modal-content [href], .modal-content input, .modal-content select, .modal-content textarea, .modal-content [tabindex]:not([tabindex="-1"])'
  );
  (firstFocusable || modal).focus();
  return {
    close: () => removeModal(modal, true)
  };
}
function closeAllModals() {
  for (const { close } of [...openModals]) close();
}
function isModalOpen() {
  return openModals.length > 0;
}
function alertModal(title, message) {
  return new Promise((resolve) => {
    openModal({
      title,
      content: message,
      actions: [{ label: "OK", variant: "primary", onClick: resolve }]
    });
  });
}
function confirmModal(title, message, options = {}) {
  return new Promise((resolve) => {
    openModal({
      title,
      content: message,
      actions: [
        { label: options.cancelLabel || "Cancelar", variant: "secondary", onClick: () => resolve(false) },
        { label: options.confirmLabel || "Confirmar", variant: "primary", onClick: () => resolve(true) }
      ]
    });
  });
}

// web/static/ui/confirm.ts
function confirm2(options) {
  return new Promise((resolve) => {
    openModal({
      title: options.title,
      content: options.message,
      actions: [
        {
          label: options.cancelLabel || "Cancelar",
          variant: "secondary",
          onClick: () => {
            closeModal2();
            resolve(false);
          }
        },
        {
          label: options.confirmLabel || "Confirmar",
          variant: options.variant === "danger" ? "danger" : "primary",
          onClick: () => {
            closeModal2();
            resolve(true);
          }
        }
      ],
      onClose: () => resolve(false)
    });
  });
}
function confirmDangerous(options) {
  return new Promise((resolve) => {
    openModal({
      title: options.title,
      content: options.message,
      actions: [
        {
          label: options.cancelLabel || "Cancelar",
          variant: "secondary",
          onClick: () => {
            closeModal2();
            resolve(false);
          }
        },
        {
          label: "Continuar",
          variant: "danger",
          onClick: () => {
            closeModal2();
            openModal({
              title: options.step2Title || "\xBFEst\xE1s completamente seguro?",
              content: options.step2Message,
              actions: [
                {
                  label: options.cancelLabel || "Cancelar",
                  variant: "secondary",
                  onClick: () => {
                    closeModal2();
                    resolve(false);
                  }
                },
                {
                  label: options.confirmLabel || "S\xED, confirmar",
                  variant: "danger",
                  onClick: () => {
                    closeModal2();
                    resolve(true);
                  }
                }
              ],
              onClose: () => resolve(false)
            });
          }
        }
      ],
      onClose: () => resolve(false)
    });
  });
}

// node_modules/@noble/hashes/_u64.js
var U32_MASK64 = /* @__PURE__ */ (() => BigInt(2 ** 32 - 1))();
var _32n = /* @__PURE__ */ BigInt(32);
function fromBig(n, le = false) {
  if (le)
    return { h: Number(n & U32_MASK64), l: Number(n >> _32n & U32_MASK64) };
  return { h: Number(n >> _32n & U32_MASK64) | 0, l: Number(n & U32_MASK64) | 0 };
}
function split(lst, le = false) {
  const len = lst.length;
  let Ah = new Uint32Array(len);
  let Al = new Uint32Array(len);
  for (let i = 0; i < len; i++) {
    const { h, l } = fromBig(lst[i], le);
    [Ah[i], Al[i]] = [h, l];
  }
  return [Ah, Al];
}
var toBig = (h, l) => BigInt(h >>> 0) << _32n | BigInt(l >>> 0);
var fromNumH = (n) => n / 2 ** 32 | 0;
var fromNumL = (n) => n >>> 0;
function setU64FromNum(view, byteOffset, n, isLE2) {
  const h = fromNumH(n);
  const l = fromNumL(n);
  view.setUint32(byteOffset, isLE2 ? l : h, isLE2);
  view.setUint32(byteOffset + 4, isLE2 ? h : l, isLE2);
}
var shrSH = (h, _l, s) => h >>> s;
var shrSL = (h, l, s) => h << 32 - s | l >>> s;
var rotrSH = (h, l, s) => h >>> s | l << 32 - s;
var rotrSL = (h, l, s) => h << 32 - s | l >>> s;
var rotrBH = (h, l, s) => h << 64 - s | l >>> s - 32;
var rotrBL = (h, l, s) => h >>> s - 32 | l << 64 - s;
var rotr32H = (_h, l) => l;
var rotr32L = (h, _l) => h;
function add(Ah, Al, Bh, Bl) {
  const l = (Al >>> 0) + (Bl >>> 0);
  return { h: Ah + Bh + (l / 2 ** 32 | 0) | 0, l: l | 0 };
}
var add3L = (Al, Bl, Cl) => (Al >>> 0) + (Bl >>> 0) + (Cl >>> 0);
var add3H = (low, Ah, Bh, Ch) => Ah + Bh + Ch + (low / 2 ** 32 | 0) | 0;
var add4L = (Al, Bl, Cl, Dl) => (Al >>> 0) + (Bl >>> 0) + (Cl >>> 0) + (Dl >>> 0);
var add4H = (low, Ah, Bh, Ch, Dh) => Ah + Bh + Ch + Dh + (low / 2 ** 32 | 0) | 0;
var add5L = (Al, Bl, Cl, Dl, El) => (Al >>> 0) + (Bl >>> 0) + (Cl >>> 0) + (Dl >>> 0) + (El >>> 0);
var add5H = (low, Ah, Bh, Ch, Dh, Eh) => Ah + Bh + Ch + Dh + Eh + (low / 2 ** 32 | 0) | 0;

// node_modules/@noble/hashes/utils.js
function isBytes(a) {
  return a instanceof Uint8Array || ArrayBuffer.isView(a) && a.constructor.name === "Uint8Array" && "BYTES_PER_ELEMENT" in a && a.BYTES_PER_ELEMENT === 1;
}
var atitle = (title) => title ? `"${title}" ` : "";
function anumber(n, title = "") {
  if (typeof n !== "number")
    throw new TypeError(atitle(title) + "expected number, got " + typeof n);
  if (!Number.isSafeInteger(n) || n < 0)
    throw new RangeError(atitle(title) + "expected integer >= 0, got " + n);
  return n;
}
function abool(value, title = "") {
  if (typeof value !== "boolean")
    throw new TypeError(atitle(title) + "expected boolean, got type=" + typeof value);
  return value;
}
function abytes(value, length, title = "") {
  if (isBytes(value) && (length === void 0 || value.length === length))
    return value;
  if (length !== void 0)
    anumber(length, "length");
  const bytes = isBytes(value);
  const ofLen = length !== void 0 ? ` of length ${length}` : "";
  const got = bytes ? `length=${value.length}` : `type=${typeof value}`;
  const message = atitle(title) + "expected Uint8Array" + ofLen + ", got " + got;
  if (!bytes)
    throw new TypeError(message);
  throw new RangeError(message);
}
function copyBytes(bytes) {
  return Uint8Array.from(abytes(bytes));
}
function ahash(h) {
  if (typeof h !== "function" || typeof h.create !== "function")
    throw new TypeError("expected hash wrapped by utils.createHasher");
  anumber(h.outputLen);
  anumber(h.blockLen);
  if (h.outputLen < 1 || h.blockLen < 1)
    throw new Error("hash blockLen / outputLen must be >= 1");
}
var aobject = (value, label) => {
  if (value === null || typeof value !== "object" || Array.isArray(value))
    throw new TypeError((label === "object" ? "" : `"${label}" `) + "expected object, got type=" + typeof value);
};
var aopts = (value, label) => {
  aobject(value, label);
  const proto = Object.getPrototypeOf(value);
  if (proto !== Object.prototype && proto !== null)
    throw new TypeError(`"${label}" expected plain object`);
  if (Object.hasOwn(value, "__proto__"))
    throw new TypeError(`"${label}.__proto__" is not allowed`);
};
function aexists(instance, checkFinished = true) {
  if (instance.destroyed)
    throw new Error("hash was destroyed");
  if (checkFinished && instance.finished)
    throw new Error("digest() was already called");
}
function aoutput(out, instance) {
  abytes(out, void 0, "output");
  const min = instance.outputLen;
  if (!(out.length >= min)) {
    throw new RangeError('"output" expected length >= ' + min);
  }
}
function u8(arr) {
  return new Uint8Array(arr.buffer, arr.byteOffset, arr.byteLength);
}
function u32(arr) {
  return new Uint32Array(arr.buffer, arr.byteOffset, Math.floor(arr.byteLength / 4));
}
function clean(...arrays) {
  for (let i = 0; i < arrays.length; i++) {
    arrays[i].fill(0);
  }
}
function createView(arr) {
  return new DataView(arr.buffer, arr.byteOffset, arr.byteLength);
}
function rotr(word, shift) {
  return word << 32 - shift | word >>> shift;
}
function rotl(word, shift) {
  return word << shift | word >>> 32 - shift >>> 0;
}
var isLE = /* @__PURE__ */ (() => new Uint8Array(new Uint32Array([287454020]).buffer)[0] === 68)();
function byteSwap(word) {
  return word << 24 & 4278190080 | word << 8 & 16711680 | word >>> 8 & 65280 | word >>> 24 & 255;
}
var swap8IfBE = isLE ? (n) => n : (n) => byteSwap(n) >>> 0;
function byteSwap32(arr) {
  for (let i = 0; i < arr.length; i++) {
    arr[i] = byteSwap(arr[i]);
  }
  return arr;
}
var swap32IfBE = isLE ? (u) => u : byteSwap32;
var hasHexBuiltin = /* @__PURE__ */ (() => (
  // @ts-ignore
  typeof Uint8Array.from([]).toHex === "function" && typeof Uint8Array.fromHex === "function"
))();
var hexes = /* @__PURE__ */ Array.from({ length: 256 }, (_, i) => i.toString(16).padStart(2, "0"));
function bytesToHex(bytes) {
  abytes(bytes);
  if (hasHexBuiltin)
    return bytes.toHex();
  let hex = "";
  for (let i = 0; i < bytes.length; i++) {
    hex += hexes[bytes[i]];
  }
  return hex;
}
function asciiToBase16(ch) {
  return ch >= 48 && ch <= 57 ? ch - 48 : ch >= 65 && ch <= 70 ? ch - (65 - 10) : ch >= 97 && ch <= 102 ? ch - (97 - 10) : void 0;
}
function hexToBytes(hex) {
  if (typeof hex !== "string")
    throw new TypeError("hex string expected, got " + typeof hex);
  if (hasHexBuiltin) {
    try {
      return Uint8Array.fromHex(hex);
    } catch (error) {
      if (error instanceof SyntaxError)
        throw new RangeError(error.message);
      throw error;
    }
  }
  const hl = hex.length;
  const al = hl / 2;
  if (hl % 2)
    throw new RangeError("hex string expected, got unpadded hex of length " + hl);
  const array = new Uint8Array(al);
  for (let ai = 0, hi = 0; ai < al; ai++, hi += 2) {
    const n1 = asciiToBase16(hex.charCodeAt(hi));
    const n2 = asciiToBase16(hex.charCodeAt(hi + 1));
    if (n1 === void 0 || n2 === void 0) {
      const char = hex[hi] + hex[hi + 1];
      throw new RangeError('hex string expected, got non-hex character "' + char + '" at index ' + hi);
    }
    array[ai] = n1 * 16 + n2;
  }
  return array;
}
function nextTick(onReject) {
  const host = globalThis;
  if (typeof host.scheduler?.yield === "function") {
    const promise = host.scheduler.yield();
    if (onReject)
      promise.catch(onReject);
    return promise;
  }
  return new Promise((resolve) => host.setTimeout(resolve, 0));
}
async function asyncLoop(iters, tick, cb, onReject) {
  anumber(iters, "iters");
  anumber(tick, "tick");
  if (typeof cb !== "function")
    throw new TypeError("callback must be a function");
  let ts = Date.now();
  for (let i = 0; i < iters; i++) {
    cb(i);
    const diff = Date.now() - ts;
    if (diff >= 0 && diff < tick)
      continue;
    await nextTick(onReject);
    ts = Date.now();
  }
}
function utf8ToBytes(str) {
  if (typeof str !== "string")
    throw new TypeError("string expected");
  const encoded = new TextEncoder().encode(str);
  try {
    return new Uint8Array(encoded);
  } finally {
    clean(encoded);
  }
}
function kdfInputToBytes(data, errorTitle = "") {
  if (typeof data === "string")
    return utf8ToBytes(data);
  return abytes(data, void 0, errorTitle);
}
function concatBytes(...arrays) {
  let sum = 0;
  for (let i = 0; i < arrays.length; i++) {
    const a = arrays[i];
    abytes(a);
    sum += a.length;
  }
  const res = new Uint8Array(sum);
  for (let i = 0, pad = 0; i < arrays.length; i++) {
    const a = arrays[i];
    res.set(a, pad);
    pad += a.length;
  }
  return res;
}
var validateObject = (object, fields = {}, optFields = {}, title = "object") => {
  aobject(object, title);
  aobject(fields, "fields");
  aobject(optFields, "optFields");
  function checkField(fieldName, expectedType, isOpt) {
    const label = title === "object" ? `param "${String(fieldName)}"` : `"${title}.${String(fieldName)}"`;
    const val = object[fieldName];
    if (!Object.hasOwn(object, fieldName) && (isOpt ? val !== void 0 : expectedType !== "function")) {
      throw new TypeError(`${label} is invalid: expected own property`);
    }
    if (isOpt && val === void 0)
      return;
    const current = typeof val;
    if (current !== expectedType || val === null)
      throw new TypeError(`${label} is invalid: expected ${expectedType}, got ${current}`);
  }
  const iter = (f, isOpt) => Object.entries(f).forEach(([k, v]) => checkField(k, v, isOpt));
  iter(fields, false);
  iter(optFields, true);
};
function checkOpts(defaults, opts, title = "opts") {
  aopts(defaults, "defaults");
  if (opts !== void 0)
    aopts(opts, title);
  const merged = Object.assign(/* @__PURE__ */ Object.create(null), defaults, opts);
  return merged;
}
function createHasher(hashCons, info = {}) {
  if (typeof hashCons !== "function")
    throw new TypeError('"hashCons" expected function, got type=' + typeof hashCons);
  info = checkOpts({}, info, "info");
  const hashC = (msg, opts) => hashCons(opts).update(msg).digest();
  const tmp = hashCons(void 0);
  hashC.outputLen = tmp.outputLen;
  hashC.blockLen = tmp.blockLen;
  hashC.canXOF = tmp.canXOF;
  hashC.create = (opts) => hashCons(opts);
  Object.assign(hashC, info);
  return Object.freeze(hashC);
}
function randomBytes(bytesLength = 32) {
  anumber(bytesLength, "bytesLength");
  const cr = typeof globalThis === "object" ? globalThis.crypto : null;
  if (typeof cr?.getRandomValues !== "function")
    throw new Error("crypto.getRandomValues must be defined");
  if (bytesLength > 65536)
    throw new RangeError(`"bytesLength" expected <= 65536, got ${bytesLength}`);
  return cr.getRandomValues(new Uint8Array(bytesLength));
}
var oidNist = (suffix) => ({
  // Current NIST hashAlgs suffixes used here fit in one DER subidentifier octet.
  // Larger suffix values would need base-128 OID encoding and a different length byte.
  oid: Uint8Array.from([6, 9, 96, 134, 72, 1, 101, 3, 4, 2, suffix])
});

// node_modules/@noble/hashes/_md.js
function Chi(a, b, c) {
  return a & b ^ ~a & c;
}
function Maj(a, b, c) {
  return a & b ^ a & c ^ b & c;
}
var HashMD = class {
  blockLen;
  outputLen;
  canXOF = false;
  padOffset;
  isLE;
  // For partial updates less than block size
  buffer;
  view;
  finished = false;
  length = 0;
  pos = 0;
  destroyed = false;
  constructor(blockLen, outputLen, padOffset, isLE2) {
    this.blockLen = blockLen;
    this.outputLen = outputLen;
    this.padOffset = padOffset;
    this.isLE = isLE2;
    this.buffer = new Uint8Array(blockLen);
    this.view = createView(this.buffer);
  }
  update(data) {
    aexists(this);
    abytes(data);
    const { view, buffer, blockLen } = this;
    const len = data.length;
    let processed = false;
    for (let pos = 0; pos < len; ) {
      const take = Math.min(blockLen - this.pos, len - pos);
      if (take === blockLen) {
        const dataView = createView(data);
        for (; blockLen <= len - pos; pos += blockLen)
          this.process(dataView, pos);
        processed = true;
        continue;
      }
      buffer.set(pos === 0 && take === len ? data : data.subarray(pos, pos + take), this.pos);
      this.pos += take;
      pos += take;
      if (this.pos === blockLen) {
        this.process(view, 0);
        this.pos = 0;
        processed = true;
      }
    }
    this.length += data.length;
    if (processed)
      this.roundClean();
    return this;
  }
  digestInto(out) {
    aexists(this);
    aoutput(out, this);
    this.finished = true;
    const { buffer, view, blockLen, isLE: isLE2 } = this;
    let { pos } = this;
    buffer[pos++] = 128;
    buffer.fill(0, pos);
    if (this.padOffset > blockLen - pos) {
      this.process(view, 0);
      buffer.fill(0);
    }
    setU64FromNum(view, blockLen - 8, this.length * 8, isLE2);
    this.process(view, 0);
    this.roundClean();
    const oview = out === buffer ? view : createView(out);
    const len = this.outputLen;
    const outLen = len / 4;
    const state = this.get();
    if (len % 4 || outLen > state.length)
      throw new Error("invalid outputLen");
    for (let i = 0; i < outLen; i++)
      oview.setUint32(4 * i, state[i], isLE2);
  }
  digest() {
    const { buffer, outputLen } = this;
    this.digestInto(buffer);
    const res = buffer.slice(0, outputLen);
    this.destroy();
    return res;
  }
  _cloneIntoMeta(to) {
    const { buffer, length, finished, destroyed, pos } = this;
    to.destroyed = destroyed;
    to.finished = finished;
    to.length = length;
    to.pos = pos;
    if (pos)
      to.buffer.set(buffer);
    return to;
  }
  clone() {
    return this._cloneInto();
  }
};
var SHA256_IV = /* @__PURE__ */ Uint32Array.from([
  1779033703,
  3144134277,
  1013904242,
  2773480762,
  1359893119,
  2600822924,
  528734635,
  1541459225
]);
var SHA224_IV = /* @__PURE__ */ Uint32Array.from([
  3238371032,
  914150663,
  812702999,
  4144912697,
  4290775857,
  1750603025,
  1694076839,
  3204075428
]);
var SHA384_IV = /* @__PURE__ */ Uint32Array.from([
  3418070365,
  3238371032,
  1654270250,
  914150663,
  2438529370,
  812702999,
  355462360,
  4144912697,
  1731405415,
  4290775857,
  2394180231,
  1750603025,
  3675008525,
  1694076839,
  1203062813,
  3204075428
]);
var SHA512_IV = /* @__PURE__ */ Uint32Array.from([
  1779033703,
  4089235720,
  3144134277,
  2227873595,
  1013904242,
  4271175723,
  2773480762,
  1595750129,
  1359893119,
  2917565137,
  2600822924,
  725511199,
  528734635,
  4215389547,
  1541459225,
  327033209
]);

// node_modules/@noble/hashes/sha2.js
var SHA256_K = /* @__PURE__ */ Uint32Array.from([
  1116352408,
  1899447441,
  3049323471,
  3921009573,
  961987163,
  1508970993,
  2453635748,
  2870763221,
  3624381080,
  310598401,
  607225278,
  1426881987,
  1925078388,
  2162078206,
  2614888103,
  3248222580,
  3835390401,
  4022224774,
  264347078,
  604807628,
  770255983,
  1249150122,
  1555081692,
  1996064986,
  2554220882,
  2821834349,
  2952996808,
  3210313671,
  3336571891,
  3584528711,
  113926993,
  338241895,
  666307205,
  773529912,
  1294757372,
  1396182291,
  1695183700,
  1986661051,
  2177026350,
  2456956037,
  2730485921,
  2820302411,
  3259730800,
  3345764771,
  3516065817,
  3600352804,
  4094571909,
  275423344,
  430227734,
  506948616,
  659060556,
  883997877,
  958139571,
  1322822218,
  1537002063,
  1747873779,
  1955562222,
  2024104815,
  2227730452,
  2361852424,
  2428436474,
  2756734187,
  3204031479,
  3329325298
]);
var SHA256_W = /* @__PURE__ */ new Uint32Array(64);
var SHA2_32B = class extends HashMD {
  // We cannot use array here since array allows indexing by variable
  // which means optimizer/compiler cannot use registers.
  // Numeric initializers matter: starting the fields as `undefined` changes
  // V8's field representation and makes sha256 3x slower (measured).
  A = 0;
  B = 0;
  C = 0;
  D = 0;
  E = 0;
  F = 0;
  G = 0;
  H = 0;
  constructor(outputLen, IV) {
    super(64, outputLen, 8, false);
    this.A = IV[0] | 0;
    this.B = IV[1] | 0;
    this.C = IV[2] | 0;
    this.D = IV[3] | 0;
    this.E = IV[4] | 0;
    this.F = IV[5] | 0;
    this.G = IV[6] | 0;
    this.H = IV[7] | 0;
  }
  get() {
    const { A, B, C, D, E, F, G: G2, H } = this;
    return [A, B, C, D, E, F, G2, H];
  }
  // prettier-ignore
  set(A, B, C, D, E, F, G2, H) {
    this.A = A | 0;
    this.B = B | 0;
    this.C = C | 0;
    this.D = D | 0;
    this.E = E | 0;
    this.F = F | 0;
    this.G = G2 | 0;
    this.H = H | 0;
  }
  _cloneInto(to) {
    (to ||= new this.constructor()).set(...this.get());
    return this._cloneIntoMeta(to);
  }
  process(view, offset) {
    for (let i = 0; i < 16; i++, offset += 4)
      SHA256_W[i] = view.getUint32(offset, false);
    for (let i = 16; i < 64; i++) {
      const W15 = SHA256_W[i - 15];
      const W2 = SHA256_W[i - 2];
      const s0 = rotr(W15, 7) ^ rotr(W15, 18) ^ W15 >>> 3;
      const s1 = rotr(W2, 17) ^ rotr(W2, 19) ^ W2 >>> 10;
      SHA256_W[i] = s1 + SHA256_W[i - 7] + s0 + SHA256_W[i - 16] | 0;
    }
    let { A, B, C, D, E, F, G: G2, H } = this;
    for (let i = 0; i < 64; i++) {
      const sigma1 = rotr(E, 6) ^ rotr(E, 11) ^ rotr(E, 25);
      const T1 = H + sigma1 + Chi(E, F, G2) + SHA256_K[i] + SHA256_W[i] | 0;
      const sigma0 = rotr(A, 2) ^ rotr(A, 13) ^ rotr(A, 22);
      const T2 = sigma0 + Maj(A, B, C) | 0;
      H = G2;
      G2 = F;
      F = E;
      E = D + T1 | 0;
      D = C;
      C = B;
      B = A;
      A = T1 + T2 | 0;
    }
    A = A + this.A | 0;
    B = B + this.B | 0;
    C = C + this.C | 0;
    D = D + this.D | 0;
    E = E + this.E | 0;
    F = F + this.F | 0;
    G2 = G2 + this.G | 0;
    H = H + this.H | 0;
    this.set(A, B, C, D, E, F, G2, H);
  }
  roundClean() {
    clean(SHA256_W);
  }
  destroy() {
    this.destroyed = true;
    this.set(0, 0, 0, 0, 0, 0, 0, 0);
    clean(this.buffer);
  }
};
var _SHA256 = class extends SHA2_32B {
  constructor() {
    super(32, SHA256_IV);
  }
};
var _SHA224 = class extends SHA2_32B {
  constructor() {
    super(28, SHA224_IV);
  }
};
var K512 = /* @__PURE__ */ (() => split([
  "0x428a2f98d728ae22",
  "0x7137449123ef65cd",
  "0xb5c0fbcfec4d3b2f",
  "0xe9b5dba58189dbbc",
  "0x3956c25bf348b538",
  "0x59f111f1b605d019",
  "0x923f82a4af194f9b",
  "0xab1c5ed5da6d8118",
  "0xd807aa98a3030242",
  "0x12835b0145706fbe",
  "0x243185be4ee4b28c",
  "0x550c7dc3d5ffb4e2",
  "0x72be5d74f27b896f",
  "0x80deb1fe3b1696b1",
  "0x9bdc06a725c71235",
  "0xc19bf174cf692694",
  "0xe49b69c19ef14ad2",
  "0xefbe4786384f25e3",
  "0x0fc19dc68b8cd5b5",
  "0x240ca1cc77ac9c65",
  "0x2de92c6f592b0275",
  "0x4a7484aa6ea6e483",
  "0x5cb0a9dcbd41fbd4",
  "0x76f988da831153b5",
  "0x983e5152ee66dfab",
  "0xa831c66d2db43210",
  "0xb00327c898fb213f",
  "0xbf597fc7beef0ee4",
  "0xc6e00bf33da88fc2",
  "0xd5a79147930aa725",
  "0x06ca6351e003826f",
  "0x142929670a0e6e70",
  "0x27b70a8546d22ffc",
  "0x2e1b21385c26c926",
  "0x4d2c6dfc5ac42aed",
  "0x53380d139d95b3df",
  "0x650a73548baf63de",
  "0x766a0abb3c77b2a8",
  "0x81c2c92e47edaee6",
  "0x92722c851482353b",
  "0xa2bfe8a14cf10364",
  "0xa81a664bbc423001",
  "0xc24b8b70d0f89791",
  "0xc76c51a30654be30",
  "0xd192e819d6ef5218",
  "0xd69906245565a910",
  "0xf40e35855771202a",
  "0x106aa07032bbd1b8",
  "0x19a4c116b8d2d0c8",
  "0x1e376c085141ab53",
  "0x2748774cdf8eeb99",
  "0x34b0bcb5e19b48a8",
  "0x391c0cb3c5c95a63",
  "0x4ed8aa4ae3418acb",
  "0x5b9cca4f7763e373",
  "0x682e6ff3d6b2b8a3",
  "0x748f82ee5defb2fc",
  "0x78a5636f43172f60",
  "0x84c87814a1f0ab72",
  "0x8cc702081a6439ec",
  "0x90befffa23631e28",
  "0xa4506cebde82bde9",
  "0xbef9a3f7b2c67915",
  "0xc67178f2e372532b",
  "0xca273eceea26619c",
  "0xd186b8c721c0c207",
  "0xeada7dd6cde0eb1e",
  "0xf57d4f7fee6ed178",
  "0x06f067aa72176fba",
  "0x0a637dc5a2c898a6",
  "0x113f9804bef90dae",
  "0x1b710b35131c471b",
  "0x28db77f523047d84",
  "0x32caab7b40c72493",
  "0x3c9ebe0a15c9bebc",
  "0x431d67c49c100d4c",
  "0x4cc5d4becb3e42b6",
  "0x597f299cfc657e2a",
  "0x5fcb6fab3ad6faec",
  "0x6c44198c4a475817"
].map((n) => BigInt(n))))();
var SHA512_Kh = /* @__PURE__ */ (() => K512[0])();
var SHA512_Kl = /* @__PURE__ */ (() => K512[1])();
var SHA512_W_H = /* @__PURE__ */ new Uint32Array(80);
var SHA512_W_L = /* @__PURE__ */ new Uint32Array(80);
var SHA2_64B = class extends HashMD {
  // We cannot use array here since array allows indexing by variable
  // which means optimizer/compiler cannot use registers.
  // h -- high 32 bits, l -- low 32 bits
  // Numeric initializers matter: starting the fields as `undefined` changes
  // V8's field representation and slows hashing down (measured on sha256).
  Ah = 0;
  Al = 0;
  Bh = 0;
  Bl = 0;
  Ch = 0;
  Cl = 0;
  Dh = 0;
  Dl = 0;
  Eh = 0;
  El = 0;
  Fh = 0;
  Fl = 0;
  Gh = 0;
  Gl = 0;
  Hh = 0;
  Hl = 0;
  constructor(outputLen, IV) {
    super(128, outputLen, 16, false);
    this.Ah = IV[0] | 0;
    this.Al = IV[1] | 0;
    this.Bh = IV[2] | 0;
    this.Bl = IV[3] | 0;
    this.Ch = IV[4] | 0;
    this.Cl = IV[5] | 0;
    this.Dh = IV[6] | 0;
    this.Dl = IV[7] | 0;
    this.Eh = IV[8] | 0;
    this.El = IV[9] | 0;
    this.Fh = IV[10] | 0;
    this.Fl = IV[11] | 0;
    this.Gh = IV[12] | 0;
    this.Gl = IV[13] | 0;
    this.Hh = IV[14] | 0;
    this.Hl = IV[15] | 0;
  }
  // prettier-ignore
  get() {
    const { Ah, Al, Bh, Bl, Ch, Cl, Dh, Dl, Eh, El, Fh, Fl, Gh, Gl, Hh, Hl } = this;
    return [Ah, Al, Bh, Bl, Ch, Cl, Dh, Dl, Eh, El, Fh, Fl, Gh, Gl, Hh, Hl];
  }
  // prettier-ignore
  set(Ah, Al, Bh, Bl, Ch, Cl, Dh, Dl, Eh, El, Fh, Fl, Gh, Gl, Hh, Hl) {
    this.Ah = Ah | 0;
    this.Al = Al | 0;
    this.Bh = Bh | 0;
    this.Bl = Bl | 0;
    this.Ch = Ch | 0;
    this.Cl = Cl | 0;
    this.Dh = Dh | 0;
    this.Dl = Dl | 0;
    this.Eh = Eh | 0;
    this.El = El | 0;
    this.Fh = Fh | 0;
    this.Fl = Fl | 0;
    this.Gh = Gh | 0;
    this.Gl = Gl | 0;
    this.Hh = Hh | 0;
    this.Hl = Hl | 0;
  }
  _cloneInto(to) {
    (to ||= new this.constructor()).set(...this.get());
    return this._cloneIntoMeta(to);
  }
  process(view, offset) {
    for (let i = 0; i < 16; i++, offset += 4) {
      SHA512_W_H[i] = view.getUint32(offset);
      SHA512_W_L[i] = view.getUint32(offset += 4);
    }
    for (let i = 16; i < 80; i++) {
      const W15h = SHA512_W_H[i - 15] | 0;
      const W15l = SHA512_W_L[i - 15] | 0;
      const s0h = rotrSH(W15h, W15l, 1) ^ rotrSH(W15h, W15l, 8) ^ shrSH(W15h, W15l, 7);
      const s0l = rotrSL(W15h, W15l, 1) ^ rotrSL(W15h, W15l, 8) ^ shrSL(W15h, W15l, 7);
      const W2h = SHA512_W_H[i - 2] | 0;
      const W2l = SHA512_W_L[i - 2] | 0;
      const s1h = rotrSH(W2h, W2l, 19) ^ rotrBH(W2h, W2l, 61) ^ shrSH(W2h, W2l, 6);
      const s1l = rotrSL(W2h, W2l, 19) ^ rotrBL(W2h, W2l, 61) ^ shrSL(W2h, W2l, 6);
      const SUMl = add4L(s0l, s1l, SHA512_W_L[i - 7], SHA512_W_L[i - 16]);
      const SUMh = add4H(SUMl, s0h, s1h, SHA512_W_H[i - 7], SHA512_W_H[i - 16]);
      SHA512_W_H[i] = SUMh | 0;
      SHA512_W_L[i] = SUMl | 0;
    }
    let { Ah, Al, Bh, Bl, Ch, Cl, Dh, Dl, Eh, El, Fh, Fl, Gh, Gl, Hh, Hl } = this;
    for (let i = 0; i < 80; i++) {
      const sigma1h = rotrSH(Eh, El, 14) ^ rotrSH(Eh, El, 18) ^ rotrBH(Eh, El, 41);
      const sigma1l = rotrSL(Eh, El, 14) ^ rotrSL(Eh, El, 18) ^ rotrBL(Eh, El, 41);
      const CHIh = Eh & Fh ^ ~Eh & Gh;
      const CHIl = El & Fl ^ ~El & Gl;
      const T1ll = add5L(Hl, sigma1l, CHIl, SHA512_Kl[i], SHA512_W_L[i]);
      const T1h = add5H(T1ll, Hh, sigma1h, CHIh, SHA512_Kh[i], SHA512_W_H[i]);
      const T1l = T1ll | 0;
      const sigma0h = rotrSH(Ah, Al, 28) ^ rotrBH(Ah, Al, 34) ^ rotrBH(Ah, Al, 39);
      const sigma0l = rotrSL(Ah, Al, 28) ^ rotrBL(Ah, Al, 34) ^ rotrBL(Ah, Al, 39);
      const MAJh = Ah & Bh ^ Ah & Ch ^ Bh & Ch;
      const MAJl = Al & Bl ^ Al & Cl ^ Bl & Cl;
      Hh = Gh | 0;
      Hl = Gl | 0;
      Gh = Fh | 0;
      Gl = Fl | 0;
      Fh = Eh | 0;
      Fl = El | 0;
      ({ h: Eh, l: El } = add(Dh | 0, Dl | 0, T1h | 0, T1l | 0));
      Dh = Ch | 0;
      Dl = Cl | 0;
      Ch = Bh | 0;
      Cl = Bl | 0;
      Bh = Ah | 0;
      Bl = Al | 0;
      const All = add3L(T1l, sigma0l, MAJl);
      Ah = add3H(All, T1h, sigma0h, MAJh);
      Al = All | 0;
    }
    ({ h: Ah, l: Al } = add(this.Ah | 0, this.Al | 0, Ah | 0, Al | 0));
    ({ h: Bh, l: Bl } = add(this.Bh | 0, this.Bl | 0, Bh | 0, Bl | 0));
    ({ h: Ch, l: Cl } = add(this.Ch | 0, this.Cl | 0, Ch | 0, Cl | 0));
    ({ h: Dh, l: Dl } = add(this.Dh | 0, this.Dl | 0, Dh | 0, Dl | 0));
    ({ h: Eh, l: El } = add(this.Eh | 0, this.El | 0, Eh | 0, El | 0));
    ({ h: Fh, l: Fl } = add(this.Fh | 0, this.Fl | 0, Fh | 0, Fl | 0));
    ({ h: Gh, l: Gl } = add(this.Gh | 0, this.Gl | 0, Gh | 0, Gl | 0));
    ({ h: Hh, l: Hl } = add(this.Hh | 0, this.Hl | 0, Hh | 0, Hl | 0));
    this.set(Ah, Al, Bh, Bl, Ch, Cl, Dh, Dl, Eh, El, Fh, Fl, Gh, Gl, Hh, Hl);
  }
  roundClean() {
    clean(SHA512_W_H, SHA512_W_L);
  }
  destroy() {
    this.destroyed = true;
    clean(this.buffer);
    this.set(0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0);
  }
};
var _SHA512 = class extends SHA2_64B {
  constructor() {
    super(64, SHA512_IV);
  }
};
var _SHA384 = class extends SHA2_64B {
  constructor() {
    super(48, SHA384_IV);
  }
};
var T224_IV = /* @__PURE__ */ Uint32Array.from([
  2352822216,
  424955298,
  1944164710,
  2312950998,
  502970286,
  855612546,
  1738396948,
  1479516111,
  258812777,
  2077511080,
  2011393907,
  79989058,
  1067287976,
  1780299464,
  286451373,
  2446758561
]);
var T256_IV = /* @__PURE__ */ Uint32Array.from([
  573645204,
  4230739756,
  2673172387,
  3360449730,
  596883563,
  1867755857,
  2520282905,
  1497426621,
  2519219938,
  2827943907,
  3193839141,
  1401305490,
  721525244,
  746961066,
  246885852,
  2177182882
]);
var _SHA512_224 = class extends SHA2_64B {
  constructor() {
    super(28, T224_IV);
  }
};
var _SHA512_256 = class extends SHA2_64B {
  constructor() {
    super(32, T256_IV);
  }
};
var sha256 = /* @__PURE__ */ createHasher(
  () => new _SHA256(),
  /* @__PURE__ */ oidNist(1)
);
var sha224 = /* @__PURE__ */ createHasher(
  () => new _SHA224(),
  /* @__PURE__ */ oidNist(4)
);
var sha512 = /* @__PURE__ */ createHasher(
  () => new _SHA512(),
  /* @__PURE__ */ oidNist(3)
);
var sha384 = /* @__PURE__ */ createHasher(
  () => new _SHA384(),
  /* @__PURE__ */ oidNist(2)
);
var sha512_256 = /* @__PURE__ */ createHasher(
  () => new _SHA512_256(),
  /* @__PURE__ */ oidNist(6)
);
var sha512_224 = /* @__PURE__ */ createHasher(
  () => new _SHA512_224(),
  /* @__PURE__ */ oidNist(5)
);

// node_modules/@noble/ed25519/index.js
var freeze = Object.freeze;
var P = 0x7fffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffedn;
var N = 0x1000000000000000000000000000000014def9dea2f79cd65812631a5cf5d3edn;
var _d = 0x52036cee2b6ffe738cc740797779e89800700a4d4141d8ab75eb4dca135978a3n;
var Gx = 0x216936d3cd6e53fec0a4e231fdd6dc5c692cc7609525a7b2c9562d608f25d51an;
var Gy = 0x6666666666666666666666666666666666666666666666666666666666666658n;
var _a = P - 1n;
var ed25519_CURVE = freeze({
  p: P,
  n: N,
  h: 8n,
  a: _a,
  d: _d,
  Gx,
  Gy
});
var LEN = 32;
var isBytes2 = (a) => {
  return a instanceof Uint8Array || ArrayBuffer.isView(a) && a.constructor.name === "Uint8Array" && a.BYTES_PER_ELEMENT === 1;
};
var abytes2 = (value, length, title = "") => {
  if (isBytes2(value) && (length === void 0 || value.length === length))
    return value;
  const bytes = isBytes2(value);
  const ofLen = length !== void 0 ? ` of length ${length}` : "";
  const got = bytes ? `length=${value.length}` : `type=${typeof value}`;
  const message = (title ? `"${title}" ` : "") + "expected Uint8Array" + ofLen + ", got " + got;
  if (!bytes)
    throw new TypeError(message);
  throw new RangeError(message);
};
var snapshotBytes = (value, title = "", length) => Uint8Array.from(abytes2(value, length, title));
var padh = (n, pad) => n.toString(16).padStart(pad, "0");
var bytesToHex2 = (bytes) => {
  let hex = "";
  for (const byte of abytes2(bytes))
    hex += padh(byte, 2);
  return hex;
};
var hexToBytes2 = (hex) => {
  const e = "hex invalid";
  if (typeof hex !== "string")
    throw new TypeError(e);
  if (hex.length % 2 || !/^[\da-f]*$/i.test(hex))
    throw new RangeError(e);
  const array = new Uint8Array(hex.length / 2);
  for (let ai = 0, hi = 0; ai < array.length; ai++, hi += 2) {
    const n1 = hex.charCodeAt(hi);
    const n2 = hex.charCodeAt(hi + 1);
    array[ai] = ((n1 & 15) + (n1 >> 6) * 9) * 16 + (n2 & 15) + (n2 >> 6) * 9;
  }
  return array;
};
var concatBytes2 = (...arrays) => {
  let sum = 0;
  for (const a of arrays)
    sum += abytes2(a).length;
  const res = new Uint8Array(sum);
  let pad = 0;
  for (const a of arrays) {
    res.set(a, pad);
    pad += a.length;
  }
  return res;
};
var randomBytes2 = (len = LEN) => {
  const c = globalThis?.crypto;
  if (typeof c?.getRandomValues !== "function")
    throw new Error("crypto.getRandomValues must be defined, consider polyfill");
  return c.getRandomValues(new Uint8Array(len));
};
var arange = (n, min, max, msg = "bad number: out of range") => {
  if (typeof n !== "bigint")
    throw new TypeError(msg);
  if (min <= n && n < max)
    return n;
  throw new RangeError(msg);
};
var mod = (a, b = P) => (a %= b) >= 0n ? a : b + a;
var P_MASK = (1n << 255n) - 1n;
var modP = (num) => {
  if (num < 0n)
    throw new RangeError("negative coordinate");
  let r = (num >> 255n) * 19n + (num & P_MASK);
  r = (r >> 255n) * 19n + (r & P_MASK);
  return r % P;
};
var modN = (a) => mod(a, N);
var invert = (number, modulo) => {
  if (number === 0n)
    throw new Error("invert: expected non-zero number");
  if (modulo <= 1n)
    throw new Error("invert: expected modulus > 1, got " + modulo);
  let a = mod(number, modulo);
  let b = modulo;
  let x = 0n, u = 1n;
  while (a !== 0n) {
    const q = b / a;
    const r = b - a * q;
    const m = x - u * q;
    b = a, a = r, x = u, u = m;
  }
  const gcd = b;
  if (gcd !== 1n)
    throw new Error("invert: does not exist");
  return mod(x, modulo);
};
var _hash = (name) => {
  const fn = hashes[name];
  if (typeof fn !== "function")
    throw new Error("hashes." + name + " not set");
  return fn;
};
var callHash = (name, ...m) => abytes2(_hash(name)(concatBytes2(...m)), 64, "digest");
var callHashAsync = async (name, ...m) => abytes2(await _hash(name)(concatBytes2(...m)), 64, "digest");
var hash = (msg) => callHash("sha512", abytes2(msg, void 0, "message"));
var apoint = (p) => {
  if (p instanceof Point)
    return p;
  throw new TypeError("Point expected");
};
var B256 = 2n ** 256n;
var Point = class _Point {
  static BASE;
  static ZERO;
  X;
  Y;
  Z;
  T;
  // Constructor only bounds-checks and freezes XYZT coordinates; it does not prove the point is
  // on-curve or that T matches X*Y/Z.
  constructor(X, Y, Z, T) {
    const max = B256;
    this.X = arange(X, 0n, max);
    this.Y = arange(Y, 0n, max);
    this.Z = arange(Z, 1n, max);
    this.T = arange(T, 0n, max);
    freeze(this);
  }
  static CURVE() {
    return ed25519_CURVE;
  }
  static fromAffine(p) {
    return new _Point(p.x, p.y, 1n, modP(p.x * p.y));
  }
  /** RFC8032 5.1.3: Uint8Array to Point. */
  static fromBytes(bytes, zip215 = false) {
    const normed = snapshotBytes(bytes, "point", LEN);
    const lastByte = normed[31];
    normed[31] = lastByte & ~128;
    const y = bytesToNumberLE(normed);
    if (!zip215)
      arange(y, 0n, P);
    const y2 = modP(y * y);
    const u = mod(y2 - 1n);
    const v = modP(_d * y2 + 1n);
    let { isValid, value: x } = uvRatio(u, v);
    if (!isValid)
      throw new Error("bad point: y not sqrt");
    const isLastByteOdd = !!(lastByte & 128);
    if (!zip215 && x === 0n && isLastByteOdd)
      throw new Error("bad point: x==0, isLastByteOdd");
    if (isLastByteOdd !== !!(x & 1n))
      x = mod(-x);
    return new _Point(x, y, 1n, modP(x * y));
  }
  static fromHex(hex, zip215) {
    return _Point.fromBytes(hexToBytes2(hex), zip215);
  }
  get x() {
    return this.toAffine().x;
  }
  get y() {
    return this.toAffine().y;
  }
  /** Checks if the point is valid and on-curve. */
  assertValidity() {
    const a = _a;
    const d = _d;
    const p = this;
    if (p.is0())
      throw new Error("bad point: ZERO");
    const { X, Y, Z, T } = p;
    const X2 = modP(X * X);
    const Y2 = modP(Y * Y);
    const Z2 = modP(Z * Z);
    const Z4 = modP(Z2 * Z2);
    const aX2 = modP(X2 * a);
    const left = modP(Z2 * (aX2 + Y2));
    const right = mod(Z4 + modP(d * modP(X2 * Y2)));
    if (left !== right)
      throw new Error("bad point: equation left != right (1)");
    const XY = modP(X * Y);
    const ZT = modP(Z * T);
    if (XY !== ZT)
      throw new Error("bad point: equation left != right (2)");
    return this;
  }
  /** Equality check: compare points P&Q. */
  equals(other) {
    const { X: X1, Y: Y1, Z: Z1 } = this;
    const { X: X2, Y: Y2, Z: Z2 } = apoint(other);
    return modP(X1 * Z2) === modP(X2 * Z1) && modP(Y1 * Z2) === modP(Y2 * Z1);
  }
  is0() {
    return this.equals(I);
  }
  /** Flip point over y coordinate. */
  negate() {
    return new _Point(mod(-this.X), this.Y, this.Z, mod(-this.T));
  }
  /** Point doubling. Complete formula. Cost: `4M + 4S + 1*a + 6add + 1*2`. */
  double() {
    const { X: X1, Y: Y1, Z: Z1 } = this;
    const a = _a;
    const A = modP(X1 * X1);
    const B = modP(Y1 * Y1);
    const C = modP(2n * Z1 * Z1);
    const D = modP(a * A);
    const x1y1 = mod(X1 + Y1);
    const E = mod(modP(x1y1 * x1y1) - A - B);
    const G2 = mod(D + B);
    const F = mod(G2 - C);
    const H = mod(D - B);
    const X3 = modP(E * F);
    const Y3 = modP(G2 * H);
    const T3 = modP(E * H);
    const Z3 = modP(F * G2);
    return new _Point(X3, Y3, Z3, T3);
  }
  /** Point addition. Complete formula. Cost: `9M + 1*a + 1*d + 7add`. */
  add(other) {
    const { X: X1, Y: Y1, Z: Z1, T: T1 } = this;
    const { X: X2, Y: Y2, Z: Z2, T: T2 } = apoint(other);
    const a = _a;
    const d = _d;
    const A = modP(X1 * X2);
    const B = modP(Y1 * Y2);
    const C = modP(modP(T1 * d) * T2);
    const D = modP(Z1 * Z2);
    const E = mod(modP(mod(X1 + Y1) * mod(X2 + Y2)) - A - B);
    const F = mod(D - C);
    const G2 = mod(D + C);
    const H = mod(B - modP(a * A));
    const X3 = modP(E * F);
    const Y3 = modP(G2 * H);
    const T3 = modP(E * H);
    const Z3 = modP(F * G2);
    return new _Point(X3, Y3, Z3, T3);
  }
  subtract(other) {
    return this.add(apoint(other).negate());
  }
  /**
   * Point-by-scalar multiplication. Safe mode requires `1 <= n < CURVE.n`.
   * Unsafe mode additionally permits `n = 0` and returns the identity point for that case.
   * Uses {@link wNAF} for base point.
   * Uses fake point to mitigate side-channel leakage.
   * @param n - scalar by which point is multiplied
   * @param safe - safe mode guards against timing attacks; unsafe mode is faster
   */
  multiply(n, safe = true) {
    if (!safe && n === 0n)
      return I;
    arange(n, 1n, N);
    if (!safe && this.is0())
      return I;
    if (n === 1n)
      return this;
    if (this.equals(G))
      return wNAF(n).p;
    let p = I;
    let f = G;
    let d = this;
    for (let i = 0; safe ? i < 256 : n > 0n; i++) {
      if (n & 1n)
        p = p.add(d);
      else if (safe)
        f = f.add(d);
      d = d.double();
      n >>= 1n;
    }
    return p;
  }
  multiplyUnsafe(scalar) {
    return this.multiply(scalar, false);
  }
  /** Convert point to 2d xy affine point. (X, Y, Z) ∋ (x=X/Z, y=Y/Z) */
  toAffine() {
    const { X, Y, Z } = this;
    if (this.equals(I))
      return { x: 0n, y: 1n };
    const iz = invert(Z, P);
    if (modP(Z * iz) !== 1n)
      throw new Error("invalid inverse");
    return { x: modP(X * iz), y: modP(Y * iz) };
  }
  toBytes() {
    const { x, y } = this.toAffine();
    const b = numTo32bLE(y);
    b[31] |= x & 1n ? 128 : 0;
    return b;
  }
  toHex() {
    return bytesToHex2(this.toBytes());
  }
  clearCofactor() {
    return this.multiply(8n, false);
  }
  isSmallOrder() {
    return this.clearCofactor().is0();
  }
  isTorsionFree() {
    return this.multiply(N / 2n, false).double().add(this).is0();
  }
};
var G = new Point(Gx, Gy, 1n, mod(Gx * Gy));
var I = new Point(0n, 1n, 1n, 0n);
Point.BASE = G;
Point.ZERO = I;
var numTo32bLE = (num) => hexToBytes2(padh(arange(num, 0n, B256), 64)).reverse();
var bytesToNumberLE = (b) => BigInt("0x" + bytesToHex2(Uint8Array.from(abytes2(b)).reverse()));
var pow2 = (x, power) => {
  let r = x;
  while (power-- > 0) {
    r = modP(r * r);
  }
  return r;
};
var pow_2_252_3 = (x) => {
  const x2 = modP(x * x);
  const b2 = modP(x2 * x);
  const b4 = modP(pow2(b2, 2) * b2);
  const b5 = modP(pow2(b4, 1) * x);
  const b10 = modP(pow2(b5, 5) * b5);
  const b20 = modP(pow2(b10, 10) * b10);
  const b40 = modP(pow2(b20, 20) * b20);
  const b80 = modP(pow2(b40, 40) * b40);
  const b160 = modP(pow2(b80, 80) * b80);
  const b240 = modP(pow2(b160, 80) * b80);
  const b250 = modP(pow2(b240, 10) * b10);
  return modP(pow2(b250, 2) * x);
};
var RM1 = 0x2b8324804fc1df0b2b4d00993dfbd7a72f431806ad2fe478c4ee1b274a0ea0b0n;
var uvRatio = (u, v) => {
  const v3 = modP(v * modP(v * v));
  const v7 = modP(modP(v3 * v3) * v);
  const pow = pow_2_252_3(modP(u * v7));
  let x = modP(u * modP(v3 * pow));
  const vx2 = modP(v * modP(x * x));
  const root1 = x;
  const root2 = modP(x * RM1);
  const useRoot1 = vx2 === u;
  const useRoot2 = vx2 === mod(-u);
  const noRoot = vx2 === mod(-u * RM1);
  if (useRoot1)
    x = root1;
  if (useRoot2 || noRoot)
    x = root2;
  if ((mod(x) & 1n) === 1n)
    x = mod(-x);
  return { isValid: useRoot1 || useRoot2, value: x };
};
var modL_LE = (hash2) => modN(bytesToNumberLE(hash2));
var hashedToExtK = (hashed) => {
  const copy = snapshotBytes(hashed);
  const head = copy.slice(0, 32);
  head[0] &= 248;
  head[31] &= 127;
  head[31] |= 64;
  const prefix = copy.slice(32);
  const scalar = modL_LE(head);
  const point = G.multiply(scalar);
  const pointBytes = point.toBytes();
  return { head, prefix, scalar, point, pointBytes };
};
var getExtendedPublicKeyAsync = (secretKey) => callHashAsync("sha512Async", abytes2(secretKey, LEN, "secretKey")).then(hashedToExtK);
var getExtendedPublicKey = (secretKey) => hashedToExtK(callHash("sha512", abytes2(secretKey, LEN, "secretKey")));
var getPublicKeyAsync = (secretKey) => getExtendedPublicKeyAsync(secretKey).then((p) => p.pointBytes);
var getPublicKey = (secretKey) => getExtendedPublicKey(secretKey).pointBytes;
var hashFinishAsync = async (res) => res[1](await callHashAsync("sha512Async", res[0]));
var hashFinishSync = (res) => res[1](callHash("sha512", res[0]));
var _sign = (e, rBytes, msg) => {
  const { pointBytes: A, scalar: s } = e;
  const r = modL_LE(rBytes);
  const R = G.multiply(r).toBytes();
  const hashable = concatBytes2(R, A, msg);
  const finish = (hashed) => {
    const S = modN(r + modL_LE(hashed) * s);
    return abytes2(concatBytes2(R, numTo32bLE(S)), 64);
  };
  return [hashable, finish];
};
var signAsync = async (message, secretKey) => {
  const m = snapshotBytes(message, "message");
  const e = await getExtendedPublicKeyAsync(secretKey);
  return hashFinishAsync(_sign(e, await callHashAsync("sha512Async", e.prefix, m), m));
};
var sign = (message, secretKey) => {
  const m = snapshotBytes(message, "message");
  const e = getExtendedPublicKey(secretKey);
  return hashFinishSync(_sign(e, callHash("sha512", e.prefix, m), m));
};
var getZip215 = (options) => {
  if (options === null || typeof options !== "object")
    throw new TypeError("expected valid options object");
  return options.zip215 ?? true;
};
var _verify = (sig, msg, publicKey, options) => {
  sig = abytes2(sig, 64, "signature");
  msg = abytes2(msg, void 0, "message");
  publicKey = abytes2(publicKey, LEN, "publicKey");
  const zip215 = getZip215(options);
  const r = sig.subarray(0, LEN);
  const s = bytesToNumberLE(sig.subarray(LEN, 64));
  let A, R, SB;
  let hashable = Uint8Array.of();
  let finished = false;
  try {
    A = Point.fromBytes(publicKey, zip215);
    R = Point.fromBytes(r, zip215);
    SB = G.multiply(s, false);
    hashable = concatBytes2(r, publicKey, msg);
    finished = true;
  } catch (error) {
  }
  const finish = (hashed) => {
    if (!finished)
      return false;
    if (!zip215 && A.isSmallOrder())
      return false;
    const k = modL_LE(hashed);
    const RkA = R.add(A.multiply(k, false));
    return RkA.subtract(SB).clearCofactor().is0();
  };
  return [hashable, finish];
};
var verifyAsync = async (signature, message, publicKey, opts = {}) => hashFinishAsync(_verify(signature, message, publicKey, opts));
var verify = (signature, message, publicKey, opts = {}) => hashFinishSync(_verify(signature, message, publicKey, opts));
var etc = /* @__PURE__ */ freeze({
  bytesToHex: bytesToHex2,
  hexToBytes: hexToBytes2,
  concatBytes: concatBytes2,
  mod,
  invert,
  randomBytes: randomBytes2
});
var hashes = {
  sha512Async: async (message) => {
    const s = globalThis?.crypto?.subtle;
    if (!s)
      throw new Error("crypto.subtle must be defined, consider polyfill");
    return new Uint8Array(await s.digest("SHA-512", concatBytes2(message)));
  },
  sha512: void 0
};
var randomSecretKey = (seed) => {
  return abytes2(seed === void 0 ? randomBytes2() : seed, LEN, "seed");
};
var keygen = (seed) => {
  const secretKey = randomSecretKey(seed);
  const publicKey = getPublicKey(secretKey);
  return { secretKey, publicKey };
};
var keygenAsync = async (seed) => {
  const secretKey = randomSecretKey(seed);
  const publicKey = await getPublicKeyAsync(secretKey);
  return { secretKey, publicKey };
};
var utils = /* @__PURE__ */ freeze({
  getExtendedPublicKeyAsync,
  getExtendedPublicKey,
  randomSecretKey
});
var precompute = () => {
  const points = [];
  let p = G;
  let b;
  for (let w = 0; w < 33; w++) {
    b = p;
    points.push(b);
    for (let i = 1; i < 128; i++) {
      b = b.add(p);
      points.push(b);
    }
    p = b.double();
  }
  return points;
};
var Gpows = void 0;
var ctneg = (cnd, p) => {
  const n = p.negate();
  return cnd ? n : p;
};
var wNAF = (n) => {
  const comp = Gpows || (Gpows = precompute());
  let p = I;
  let f = G;
  for (let w = 0; w < 33; w++) {
    let wbits = Number(n & 255n);
    n >>= 8n;
    if (wbits > 128) {
      wbits -= 256;
      n += 1n;
    }
    const off = w * 128;
    const offP = off + Math.abs(wbits) - 1;
    const isOddW = w % 2 !== 0;
    const isNeg = wbits < 0;
    if (wbits === 0) {
      f = f.add(ctneg(isOddW, comp[off]));
    } else {
      p = p.add(ctneg(isNeg, comp[offP]));
    }
  }
  if (n !== 0n)
    throw new Error("invalid wnaf");
  return { p, f };
};

// web/static/lib/crypto.ts
hashes.sha512 = sha512;
function base64urlEncode(bytes) {
  return btoa(String.fromCharCode(...bytes)).replace(/\+/g, "-").replace(/\//g, "_").replace(/=/g, "");
}
function base64urlDecode(str) {
  const padding = str.length % 4 === 0 ? "" : "=".repeat(4 - str.length % 4);
  const base64 = (str + padding).replace(/-/g, "+").replace(/_/g, "/");
  const binary = atob(base64);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) {
    bytes[i] = binary.charCodeAt(i);
  }
  return bytes;
}
var webCryptoSupported = false;
async function initCrypto() {
  if (webCryptoSupported !== false && typeof crypto !== "undefined" && crypto.subtle) {
    try {
      await crypto.subtle.generateKey({ name: "Ed25519" }, false, ["sign", "verify"]);
      webCryptoSupported = true;
    } catch {
      webCryptoSupported = false;
    }
  }
}
var cryptoReady = initCrypto();
async function generateIdentity() {
  await cryptoReady;
  if (webCryptoSupported) {
    try {
      const keyPair = await crypto.subtle.generateKey(
        { name: "Ed25519" },
        true,
        // extractable
        ["sign", "verify"]
      );
      const publicKeyRaw = await crypto.subtle.exportKey("raw", keyPair.publicKey);
      const userId2 = "did:ed25519:" + base64urlEncode(new Uint8Array(publicKeyRaw));
      return {
        userId: userId2,
        publicKey: keyPair.publicKey,
        privateKey: keyPair.privateKey,
        _useNoble: false
      };
    } catch (e) {
      console.warn("Web Crypto Ed25519 failed, falling back to noble:", e);
      webCryptoSupported = false;
    }
  }
  const privateKey = utils.randomPrivateKey();
  const publicKey = getPublicKey(privateKey);
  const userId = "did:ed25519:" + base64urlEncode(publicKey);
  return {
    userId,
    publicKey,
    privateKey,
    _useNoble: true
  };
}
async function loadIdentity(privateKeyData, useNoble = false) {
  await cryptoReady;
  if (useNoble || !webCryptoSupported) {
    const privateKey2 = privateKeyData;
    const publicKey = getPublicKey(privateKey2);
    const userId = "did:ed25519:" + base64urlEncode(publicKey);
    return { userId, publicKey, privateKey: privateKey2, _useNoble: true };
  }
  const privateKey = await crypto.subtle.importKey(
    "pkcs8",
    privateKeyData,
    { name: "Ed25519" },
    true,
    ["sign"]
  );
  throw new Error("loadIdentity with Web Crypto requires public key to be stored separately - use storeIdentity/getStoredIdentity instead");
}
var IDENTITY_STORE = "espejosync-identity";
async function storeIdentity(identity) {
  const privateKeyRaw = identity._useNoble ? identity.privateKey : await crypto.subtle.exportKey("pkcs8", identity.privateKey);
  const publicKeyRaw = identity._useNoble ? identity.publicKey : await crypto.subtle.exportKey("raw", identity.publicKey);
  const db = await openDB();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(IDENTITY_STORE, "readwrite");
    const store2 = tx.objectStore(IDENTITY_STORE);
    store2.put({
      id: "local",
      userId: identity.userId,
      privateKey: privateKeyRaw,
      publicKey: publicKeyRaw,
      _useNoble: identity._useNoble,
      createdAt: Date.now()
    });
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error);
  });
}
async function getStoredIdentity() {
  const db = await openDB();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(IDENTITY_STORE, "readonly");
    const store2 = tx.objectStore(IDENTITY_STORE);
    const request = store2.get("local");
    request.onsuccess = async () => {
      const data = request.result;
      if (!data) {
        resolve(null);
        return;
      }
      try {
        let identity;
        if (data._useNoble) {
          const privateKey = data.privateKey;
          const publicKey = data.publicKey;
          identity = {
            userId: data.userId,
            privateKey,
            publicKey,
            _useNoble: true
          };
        } else {
          const privateKey = await crypto.subtle.importKey(
            "pkcs8",
            data.privateKey,
            { name: "Ed25519" },
            true,
            ["sign"]
          );
          const publicKey = await crypto.subtle.importKey(
            "raw",
            data.publicKey,
            { name: "Ed25519" },
            true,
            ["verify"]
          );
          identity = {
            userId: data.userId,
            privateKey,
            publicKey,
            _useNoble: false
          };
        }
        resolve(identity);
      } catch (e) {
        resolve(null);
      }
    };
    request.onerror = () => reject(request.error);
  });
}
function openDB() {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open("EspejoSync", 1);
    request.onupgradeneeded = () => {
      const db = request.result;
      if (!db.objectStoreNames.contains(IDENTITY_STORE)) {
        db.createObjectStore(IDENTITY_STORE, { keyPath: "id" });
      }
    };
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
}
async function getOrCreateIdentity() {
  let identity = await getStoredIdentity();
  if (identity) {
    return identity;
  }
  identity = await generateIdentity();
  await storeIdentity(identity);
  return identity;
}
function verifyUserId(userId) {
  if (!userId.startsWith("did:ed25519:")) return false;
  const b64 = userId.slice("did:ed25519:".length);
  try {
    const pub = base64urlDecode(b64);
    return pub.length === 32;
  } catch {
    return false;
  }
}
function getPublicKeyFromUserId(userId) {
  if (!verifyUserId(userId)) return null;
  const b64 = userId.slice("did:ed25519:".length);
  return base64urlDecode(b64);
}
function base64urlEncodeJSON(obj) {
  return base64urlEncode(new TextEncoder().encode(JSON.stringify(obj)));
}
async function signDataWebCrypto(data, privateKey) {
  const signature = await crypto.subtle.sign(
    { name: "Ed25519" },
    privateKey,
    new TextEncoder().encode(data)
  );
  return base64urlEncode(new Uint8Array(signature));
}
async function signDataNoble(data, privateKey) {
  const signature = await sign(new TextEncoder().encode(data), privateKey);
  return base64urlEncode(signature);
}
async function signData(data, privateKey, useNoble) {
  if (useNoble || !webCryptoSupported) {
    return signDataNoble(data, privateKey);
  }
  return signDataWebCrypto(data, privateKey);
}
async function signJWT(payload, privateKey, useNoble = false) {
  const header = { alg: "EdDSA", typ: "JWT" };
  const encodedHeader = base64urlEncodeJSON(header);
  const encodedPayload = base64urlEncodeJSON(payload);
  const signingInput = `${encodedHeader}.${encodedPayload}`;
  const signature = await signData(signingInput, privateKey, useNoble);
  return `${signingInput}.${signature}`;
}
async function verifyDataWebCrypto(data, signature, publicKey) {
  return crypto.subtle.verify(
    { name: "Ed25519" },
    publicKey,
    signature,
    new TextEncoder().encode(data)
  );
}
async function verifyDataNoble(data, signature, publicKey) {
  return verify(signature, new TextEncoder().encode(data), publicKey);
}
async function verifyJWT(token, publicKey, useNoble = false) {
  const parts = token.split(".");
  if (parts.length !== 3) return null;
  const [encodedHeader, encodedPayload, signature] = parts;
  const signingInput = `${encodedHeader}.${encodedPayload}`;
  const signatureBytes = base64urlDecode(signature);
  let valid;
  if (useNoble || !webCryptoSupported) {
    valid = await verifyDataNoble(signingInput, signatureBytes, publicKey);
  } else {
    valid = await verifyDataWebCrypto(signingInput, signatureBytes, publicKey);
  }
  if (!valid) return null;
  try {
    const payloadBytes = base64urlDecode(encodedPayload);
    const payload = JSON.parse(new TextDecoder().decode(payloadBytes));
    const now = Math.floor(Date.now() / 1e3);
    if (payload.exp && payload.exp < now) return null;
    if (payload.nbf && payload.nbf > now) return null;
    return payload;
  } catch {
    return null;
  }
}
async function importPublicKey(raw, useNoble = false) {
  if (useNoble || !webCryptoSupported) {
    return raw;
  }
  return crypto.subtle.importKey(
    "raw",
    raw,
    { name: "Ed25519" },
    true,
    ["verify"]
  );
}
async function exportPublicKey(key, useNoble = false) {
  if (useNoble || !webCryptoSupported) {
    return key;
  }
  const raw = await crypto.subtle.exportKey("raw", key);
  return new Uint8Array(raw);
}
async function createInvitationToken(params, privateKey, useNoble = false) {
  const now = Math.floor(Date.now() / 1e3);
  const exp = now + (params.expiresInDays || 7) * 24 * 60 * 60;
  const payload = {
    iss: params.issuerUserId,
    sub: "invitation",
    aud: params.targetUserId || "any",
    project_id: params.projectId,
    project_name: params.projectName,
    access: params.access,
    folder_path: params.folderPath,
    exp,
    nbf: now,
    iat: now
  };
  return signJWT(payload, privateKey, useNoble);
}
function parseInvitationUrl(url) {
  try {
    const u = new URL(url);
    if (u.protocol !== "espejosync:") return null;
    if (u.hostname !== "join") return null;
    const token = u.searchParams.get("token");
    const peerId = u.searchParams.get("peer_id");
    if (!token || !peerId) return null;
    return { token, peerId };
  } catch {
    return null;
  }
}
function buildInvitationUrl(token, peerId) {
  return `espejosync://join?token=${encodeURIComponent(token)}&peer_id=${encodeURIComponent(peerId)}`;
}
var crypto = {
  generateIdentity,
  loadIdentity,
  storeIdentity,
  getStoredIdentity,
  getOrCreateIdentity,
  verifyUserId,
  getPublicKeyFromUserId,
  signJWT,
  verifyJWT,
  importPublicKey,
  exportPublicKey,
  createInvitationToken,
  parseInvitationUrl,
  buildInvitationUrl
};

// web/static/features/users/did_dialog.js
var DID_EXAMPLE = "did:ed25519:...";
var INVALID_DID_MESSAGE = "Token de identidad inv\xE1lido. Pega el DID tal como aparece en el perfil, por ejemplo: " + DID_EXAMPLE;
function duplicateDidMessage(displayName) {
  const name = (displayName || "").trim();
  return name ? `El contacto ya existe (\xAB${name}\xBB): se conserva en tu lista sin duplicados.` : "El contacto ya existe: se conserva en tu lista sin duplicados.";
}
function defaultContactNameForDid(did) {
  return "";
}
function isAutoDefaultName(did, name) {
  return (name || "").trim() === defaultContactNameForDid(did);
}
function validateDidInput(rawDid) {
  const did = (rawDid || "").trim();
  if (!did || !verifyUserId(did)) {
    return { ok: false, error: INVALID_DID_MESSAGE };
  }
  return { ok: true, did };
}
function findDuplicateDid(contacts, did) {
  const list = contacts || [];
  for (const c of list) {
    if (c && (c.did || "") === did) return c;
  }
  return null;
}
function buildDidCreatePayload(did, displayName) {
  const typed = (displayName || "").trim();
  const payload = {
    remote_user_id: 0,
    tailcat_addr: "",
    did
  };
  if (typed) payload.display_name = typed;
  return payload;
}
async function submitDidContact({ did, displayName, existingContacts, createContact, updateContactName, inviteContact: inviteContact3, deliverInvite, autoInvite, shareContact, createShare, sendInvite, onCreated, invite }) {
  const checked = validateDidInput(did);
  if (!checked.ok) {
    return { outcome: "invalid", tone: "error", message: checked.error, contactId: null };
  }
  const cleanDid = checked.did;
  const typed = (displayName || "").trim();
  const existing = findDuplicateDid(existingContacts, cleanDid);
  if (existing) {
    if (typed && typed !== existing.display_name && typeof updateContactName === "function") {
      await updateContactName(existing.id, typed);
    }
    return {
      outcome: "duplicate-merged",
      tone: "info",
      message: duplicateDidMessage(existing.display_name),
      contactId: existing.id
    };
  }
  const created = await createContact(buildDidCreatePayload(cleanDid, typed));
  if (created && created.warning) {
    return { outcome: "duplicate-merged", tone: "info", message: created.warning, contactId: created.id || null };
  }
  const createdMessage = created && created.pending ? "Solicitud de contacto enviada: el contacto aparecer\xE1 verificado cuando la acepte." : "Contacto agregado";
  let inviteResult = null;
  const inviteFn = [inviteContact3, deliverInvite, autoInvite, shareContact, createShare, sendInvite, onCreated, invite].find((f) => typeof f === "function");
  if (inviteFn) {
    try {
      inviteResult = await inviteFn(created, cleanDid);
    } catch (e) {
      inviteResult = {
        ok: false,
        delivered: false,
        message: e && e.message ? String(e.message) : "no se pudo entregar la invitaci\xF3n"
      };
    }
  }
  if (inviteResult && inviteResult.delivered === false) {
    const msg = typeof inviteResult.message === "string" && inviteResult.message || "El contacto no fue notificado; usa el enlace para invitar manualmente";
    return {
      outcome: "created",
      tone: "warning",
      message: msg,
      contactId: created && created.id || null,
      inviteResult
    };
  }
  return { outcome: "created", tone: "success", message: createdMessage, contactId: created && created.id || null };
}

// web/static/features/users/server-url.js
function safeServerUrl(raw) {
  const value = String(raw ?? "").trim();
  if (!value) return "";
  let url;
  try {
    url = new URL(value);
  } catch (e) {
    return "";
  }
  if (url.protocol !== "http:" && url.protocol !== "https:") return "";
  if (!url.hostname) return "";
  return value;
}
function serverOptionHtml(contact) {
  const id = escapeAttr(String((contact && contact.id) ?? ""));
  const name = escapeText(contact && contact.display_name || "Servidor");
  const url = escapeAttr(safeServerUrl(contact && contact.server_url));
  return `<option value="${id}">${name} (${url})</option>`;
}

// web/static/features/sync/parking-view.js
var CANCELLABLE_SOURCES = /* @__PURE__ */ new Set(["pending_inbox", "bridge_queues", "owner_push", "server_pending"]);
var CANCELLABLE_STATES = /* @__PURE__ */ new Set(["parked", "delivered"]);
var COLLAB_PIPELINE_LABELS = {
  // Etapa 1: server_pending (to_authority)
  "server_pending:to_authority": "Enviando al servidor...",
  // Etapa 2: bridge_queues (to_authority)
  "bridge_queues:to_authority": "En servidor, enviando al propietario",
  // Etapa 3: incoming_changes (pending/review)
  "incoming_changes:pending": "Preparado para revisi\xF3n por el propietario",
  // Etapa 4: incoming_changes (accepted/rejected/superseded)
  "incoming_changes:done": "Aprobado/Rechazado por el propietario"
};
var COLLAB_PIPELINE_BADGES = {
  "server_pending:to_authority": "badge-warning",
  "bridge_queues:to_authority": "badge-success",
  "incoming_changes:pending": "badge-primary",
  "incoming_changes:done": "badge-success"
};
var MEMBER_ADDED_LABEL = "Se ha unido un miembro";
function memberAddedLabel(memberName) {
  const nombre = typeof memberName === "string" ? memberName.trim() : "";
  if (!nombre) return MEMBER_ADDED_LABEL;
  return `${escapeHtml(nombre)} se ha unido a tu proyecto`;
}
function isCancellableCollabStage(entry) {
  if (!entry || !entry.source) return false;
  const source = entry.source;
  const direction = entry.direction;
  const status = entry.review_status || entry.raw_status || entry.state;
  if (source === "server_pending" && direction === "to_authority") return true;
  if (source === "bridge_queues" && direction === "to_authority") return true;
  return false;
}
function parkingCancelButtonHtml(entry, escapeHtml4) {
  if (!entry || !isCancellableCollabStage(entry)) return "";
  const id = entry.raw_id ?? entry.id ?? "";
  const numericId = Number(id);
  if (!Number.isFinite(numericId) || numericId <= 0) return "";
  const source = escapeHtml4(String(entry.source));
  const stage = entry.source === "server_pending" ? "server_pending" : "bridge_queues";
  const stageAttr = escapeHtml4(stage);
  return `<button class="btn btn-danger btn-sm parking-cancel-btn" data-source="${source}" data-id="${numericId}" data-stage="${stageAttr}" aria-label="Cancelar env\xEDo en etapa ${stage}">Cancelar</button>`;
}
function isCancellableParkingEntry(source, state) {
  return CANCELLABLE_SOURCES.has(source) && CANCELLABLE_STATES.has(state);
}
function getParkingDirectionLabel(entry) {
  if (!entry || typeof entry !== "object") return "";
  if (entry.direction === "to_authority") return "Hacia la autoridad";
  if (entry.direction === "to_collaborator") return "Hacia el colaborador";
  return "";
}
function getParkingEntryLabel(entry) {
  const direction = getParkingDirectionLabel(entry);
  const state = getParkingStateLabel(entry);
  return [direction, state].filter(Boolean).join(" \xB7 ");
}
function getParkingSourceBadge(entry) {
  if (!entry || typeof entry !== "object") return "badge-secondary";
  const state = canonicalState(entry);
  if (!state) return entry.source ? "badge-warning" : "badge-secondary";
  if (state === "applied") return "badge-success";
  if (state === "rejected" || state === "expired") return "badge-danger";
  return "badge-warning";
}
var CHANGE_STATE_LABELS = Object.freeze({
  draft: "Borrador en el espacio de trabajo",
  parked: "En la cola del custodio, pendiente de decisi\xF3n",
  approved: "Aprobado por la autoridad; esperando aplicaci\xF3n al \xE1rbol can\xF3nico",
  applied: "En el \xE1rbol can\xF3nico del custodio",
  rejected: "Rechazado por la autoridad; el workspace conserva la copia",
  expired: "Retirado por la pol\xEDtica de retenci\xF3n sin decisi\xF3n"
});
var DELIVERY_QUALIFIER = "enviado";
var APPLYING_QUALIFIER = "en aplicaci\xF3n";
function canonicalState(entry) {
  if (!entry || typeof entry !== "object") return "";
  const raw = typeof entry.state === "string" ? entry.state : typeof entry.status === "string" ? entry.status : "";
  return Object.prototype.hasOwnProperty.call(CHANGE_STATE_LABELS, raw) ? raw : "";
}
function isDeliveryAck(entry) {
  return entry.status === 202 || entry.httpStatus === 202 || entry.state === "delivered" || entry.acked === true;
}
function isApplyingAck(entry) {
  if (canonicalState(entry) !== "applied") return false;
  const appliedAt = entry.applied_at ?? entry.appliedAt;
  const hasAppliedAt = appliedAt != null && String(appliedAt).trim() !== "";
  return hasAppliedAt || entry.appliedAck === true || entry.applying === true || entry.applied === true;
}
function getParkingStateLabel(entry) {
  if (!entry || typeof entry !== "object") return "";
  const state = canonicalState(entry);
  const acked = isDeliveryAck(entry);
  const effective = state || (acked ? "parked" : "");
  if (!effective) return "";
  const label = CHANGE_STATE_LABELS[effective];
  let result2 = label;
  if (effective === "applied" && isApplyingAck(entry)) result2 += ` \xB7 ${APPLYING_QUALIFIER}`;
  if (acked) result2 += ` \xB7 ${DELIVERY_QUALIFIER}`;
  return result2;
}
function resolveAuthorLabel(change) {
  if (!change || typeof change !== "object") return "Colaborador";
  const pick = (v) => typeof v === "string" ? v.trim() : "";
  return pick(change.author_display_name) || pick(change.author_did) || "Colaborador";
}
function membershipPendingSummary(pendingMemberships, parkingRows, approvedDIDs) {
  const list = Array.isArray(pendingMemberships) ? pendingMemberships : [];
  const approved = new Set((Array.isArray(approvedDIDs) ? approvedDIDs : []).map((d) => normalizeDidKey(String(d))));
  const norm = (v) => normalizeDidKey(typeof v === "string" ? v : "");
  const recompute = Array.isArray(parkingRows);
  const parked = recompute ? parkingRows.filter(Boolean) : [];
  const result2 = [];
  for (const entry of list) {
    if (!entry || typeof entry !== "object") continue;
    const did = typeof entry.did === "string" ? entry.did : "";
    const key = norm(did);
    if (!key || approved.has(key)) continue;
    let count = Number(entry.pending_count);
    let changeIds = Array.isArray(entry.change_ids) ? entry.change_ids : [];
    if (recompute) {
      const ids = parked.filter((p) => norm(p.author_did || p.authorDID || "") === key).map((p) => p.change_id ?? p.id ?? p.ChangeID).filter((v) => v != null);
      count = ids.length;
      changeIds = ids;
    }
    if (!Number.isFinite(count) || count <= 0) {
      count = Number(entry.pending_count) || 0;
    }
    if (count <= 0 && changeIds.length === 0) continue;
    result2.push({
      did,
      count: count || changeIds.length,
      changeIds,
      label: `${count || changeIds.length} cambios pendientes`.replace(/^1 cambios/, "1 cambio")
    });
  }
  return result2;
}
function normalizeDidKey(s) {
  const t = (s || "").trim();
  const m = t.match(/^did_ed25519_(.*)$/i);
  return (m ? "did:ed25519:" + m[1] : t).toLowerCase();
}
function membershipPendingLinkHtml(summary, escapeHtmlFn) {
  const esc = escapeHtmlFn || ((s) => String(s));
  if (!summary || typeof summary !== "object" || !(summary.count > 0)) return "";
  const label = `${summary.count} cambio${summary.count === 1 ? "" : "s"} pendiente${summary.count === 1 ? "" : "s"}`;
  const did = typeof summary.did === "string" ? summary.did : "";
  const title = did ? `Ver membres\xEDa pendiente para ${did}` : "Ver membres\xEDa pendiente";
  return `<a href="#" class="membership-pending-link" data-did="${esc(did)}" title="${esc(title)}">${esc(label)}</a>`;
}
var CAPACITY_WARNING_TEXT = "Sin capacidad: la autoridad elige destino.";
function getCapacityWarningText(info) {
  if (!info || typeof info !== "object") return "";
  if (info.capacity_warning === true || info.can_host === false) return CAPACITY_WARNING_TEXT;
  return "";
}
function renderCapacityWarning(info, escapeFn) {
  const text = getCapacityWarningText(info);
  if (!text) return "";
  const esc = typeof escapeFn === "function" ? escapeFn : escapeHtml;
  const rawDetail = info && typeof info.message === "string" ? info.message.trim() : "";
  const detail = rawDetail ? `<span class="capacity-warning-detail">${esc(rawDetail)}</span>` : "";
  return `<div class="capacity-warning" role="status" data-capacity-warning="true">${esc(text)}${detail}</div>`;
}
function renderCancelButton(entry) {
  if (!entry || !isCancellableParkingEntry(entry.source, entry.state)) {
    return "";
  }
  const id = escapeHtml(String(entry.raw_id ?? entry.id ?? ""));
  const source = escapeHtml(String(entry.source ?? ""));
  const stage = escapeHtml(String(entry.source ?? ""));
  return `<button class="btn btn-danger btn-sm parking-cancel-btn" data-id="${id}" data-source="${source}" data-stage="${stage}" title="Cancelar este envio">Cancelar</button>`;
}
var WORKSPACE_COPY_LABELS = Object.freeze({
  copy: "Copia",
  pending: "Pendiente de decisi\xF3n de la autoridad",
  sent: "enviado",
  applied: "aplicado"
});
function isWorkspaceCopia(entry) {
  if (!entry || typeof entry !== "object") return false;
  return entry.rejected === true || entry.state === "rejected" || entry.decision === "cancel" || entry.decision === "rejected";
}
function getWorkspaceCopyLabel(entry) {
  if (!entry || typeof entry !== "object") return "";
  if (isWorkspaceCopia(entry)) return WORKSPACE_COPY_LABELS.copy;
  if (entry.state === "applied") return WORKSPACE_COPY_LABELS.applied;
  if (entry.state === "delivered" || entry.acked === true) return WORKSPACE_COPY_LABELS.sent;
  return WORKSPACE_COPY_LABELS.pending;
}
function renderWorkspaceCopiaRow(entry, escapeFn, projectId) {
  if (!isWorkspaceCopia(entry)) return "";
  const esc = typeof escapeFn === "function" ? escapeFn : escapeHtml;
  const id = esc(String(entry.raw_id ?? entry.id ?? ""));
  const path = esc(String(entry.path ?? entry.original_path ?? ""));
  const label = esc(getWorkspaceCopyLabel(entry));
  const pid = esc(String(projectId ?? entry.project_id ?? ""));
  return `<tr class="copia-row" data-id="${id}" data-path="${path}" data-source="workspace"><td>${path}</td><td><span class="badge badge-secondary">${label}</span></td><td><button class="btn btn-secondary btn-sm copia-resend-btn" data-action="transfer-copia-resend" data-id="${id}" data-path="${path}" data-project-id="${pid}" title="Reenviar como cambio nuevo">Reenviar como cambio nuevo</button></td></tr>`;
}

// web/static/core/events.ts
var EventBus = class {
  listeners = /* @__PURE__ */ new Map();
  subscriptionId = 0;
  /**
   * Subscribe to an event
   */
  on(event, callback) {
    if (!this.listeners.has(event)) {
      this.listeners.set(event, /* @__PURE__ */ new Set());
    }
    this.listeners.get(event).add(callback);
    const id = ++this.subscriptionId;
    return {
      id,
      unsubscribe: () => this.off(event, callback)
    };
  }
  /**
   * Unsubscribe from an event
   */
  off(event, callback) {
    const set = this.listeners.get(event);
    if (!set) return false;
    const result2 = set.delete(callback);
    if (set.size === 0) {
      this.listeners.delete(event);
    }
    return result2;
  }
  /**
   * Emit an event to all subscribers
   */
  emit(event, data) {
    const set = this.listeners.get(event);
    if (!set) return 0;
    let count = 0;
    for (const callback of set) {
      try {
        callback(data);
        count++;
      } catch (error) {
        console.error(`Error in event handler for ${event}:`, error);
      }
    }
    return count;
  }
  /**
   * Emit an event asynchronously (non-blocking)
   */
  async emitAsync(event, data) {
    const set = this.listeners.get(event);
    if (!set) return 0;
    const promises = Array.from(set).map(async (callback) => {
      try {
        await callback(data);
        return true;
      } catch (error) {
        console.error(`Error in async event handler for ${event}:`, error);
        return false;
      }
    });
    const results = await Promise.allSettled(promises);
    return results.filter((r) => r.status === "fulfilled" && r.value).length;
  }
  /**
   * Get listener count for an event
   */
  listenerCount(event) {
    return this.listeners.get(event)?.size || 0;
  }
  /**
   * Clear all listeners for an event
   */
  clear(event) {
    this.listeners.delete(event);
  }
  /**
   * Clear all listeners
   */
  clearAll() {
    this.listeners.clear();
  }
};
var events = new EventBus();
var EventType = {
  // Sync events
  SYNC_START: "sync:start",
  SYNC_PROGRESS: "sync:progress",
  SYNC_COMPLETE: "sync:complete",
  SYNC_ERROR: "sync:error",
  SYNC_INCOMING_CHANGES: "sync:incoming_changes",
  SYNC_OUTGOING_CHANGES: "sync:outgoing_changes",
  SYNC_CONFLICT: "sync:conflict",
  SYNC_DECISION_NEEDED: "sync:decision_needed",
  // Transfer events
  TRANSFER_START: "transfer:start",
  TRANSFER_PROGRESS: "transfer:progress",
  TRANSFER_COMPLETE: "transfer:complete",
  TRANSFER_ERROR: "transfer:error",
  TRANSFER_PAUSE: "transfer:pause",
  TRANSFER_RESUME: "transfer:resume",
  TRANSFER_CANCEL: "transfer:cancel",
  // Network events
  NETWORK_STATUS_CHANGE: "network:status_change",
  NETWORK_PEER_DISCOVERED: "network:peer_discovered",
  NETWORK_PEER_LOST: "network:peer_lost",
  NETWORK_TUNNEL_CONNECTED: "network:tunnel_connected",
  NETWORK_TUNNEL_DISCONNECTED: "network:tunnel_disconnected",
  NETWORK_INVITE_RECEIVED: "network:invite_received",
  NETWORK_SHARE_RECEIVED: "network:share_received",
  // Project events
  PROJECT_CREATED: "project:created",
  PROJECT_UPDATED: "project:updated",
  PROJECT_DELETED: "project:deleted",
  PROJECT_MEMBER_ADDED: "project:member_added",
  PROJECT_MEMBER_REMOVED: "project:member_removed",
  PROJECT_MEMBER_UPDATED: "project:member_updated",
  PROJECT_OWNERSHIP_TRANSFERRED: "project:ownership_transferred",
  // User events
  User_PROFILE_UPDATED: "user:profile_updated",
  User_IDENTITY_CHANGED: "user:identity_changed",
  // UI events
  UI_TAB_CHANGED: "ui:tab_changed",
  UI_MODAL_OPEN: "ui:modal_open",
  UI_MODAL_CLOSE: "ui:modal_close",
  UI_TOAST: "ui:toast",
  UI_CONFIRM: "ui:confirm",
  UI_NOTIFICATION: "ui:notification",
  // Auth events
  AUTH_LOGIN: "auth:login",
  AUTH_LOGOUT: "auth:logout",
  AUTH_LOCKED: "auth:locked",
  AUTH_UNLOCKED: "auth:unlocked",
  // Settings events
  SETTINGS_CHANGED: "settings:changed"
};
var publishToast = (type, message, duration, action) => {
  events.emit(EventType.UI_TOAST, { type, message, duration, action });
  try {
    if (typeof document !== "undefined") {
      document.dispatchEvent(new CustomEvent("espejo:toast", { detail: { type, message, duration, action } }));
    }
  } catch {
  }
};
var emitConfirm = (data) => {
  events.emit(EventType.UI_CONFIRM, data);
};
var emitNotification = (title, body, options) => {
  events.emit(EventType.UI_NOTIFICATION, { title, body, ...options });
};
var emitProjectCreated = (projectId, projectName) => {
  events.emit(EventType.PROJECT_CREATED, { projectId, projectName });
};
var emitProjectUpdated = (projectId, projectName) => {
  events.emit(EventType.PROJECT_UPDATED, { projectId, projectName });
};
var emitMemberAdded = (projectId, userId, username, displayName, access, folderPath) => {
  events.emit(EventType.PROJECT_MEMBER_ADDED, { projectId, userId, username, displayName, access, folderPath });
};
var emitOwnershipTransferred = (projectId, projectName, fromUserId, toUserId) => {
  events.emit(EventType.PROJECT_OWNERSHIP_TRANSFERRED, { projectId, projectName, fromUserId, toUserId });
};
var emitSyncStart = (projectId, direction, remoteProjectId) => {
  events.emit(EventType.SYNC_START, { projectId, direction, remoteProjectId });
};
var emitSyncComplete = (projectId, direction, remoteProjectId) => {
  events.emit(EventType.SYNC_COMPLETE, { projectId, direction, remoteProjectId });
};
var emitIncomingChanges = (projectId, changes) => {
  events.emit(EventType.SYNC_INCOMING_CHANGES, { projectId, changes });
};
var emitTransferProgress = (remoteProjectId, phase, sent, total, transport) => {
  events.emit(EventType.TRANSFER_PROGRESS, { remoteProjectId, phase, sent, total, transport });
};
var emitNetworkStatusChange = (mode, healthy, details) => {
  events.emit(EventType.NETWORK_STATUS_CHANGE, { mode, healthy, details });
};
var emitSettingsChanged = (key, value) => {
  events.emit(EventType.SETTINGS_CHANGED, { key, value });
};
var debugEnabled = false;
var originalEmit = events.emit.bind(events);
events.emit = function(event, data) {
  if (debugEnabled) {
    console.log(`[Event] ${event}`, data);
  }
  return originalEmit(event, data);
};
events.debug = (enabled) => {
  debugEnabled = enabled;
  console.log(`Event debugging ${enabled ? "enabled" : "disabled"}`);
};

// web/static/core/store.ts
var activeComputation = null;
function signal(initialValue) {
  let value = initialValue;
  const subscribers = /* @__PURE__ */ new Set();
  const getter = () => {
    if (activeComputation) {
      activeComputation._deps.add(s);
    }
    return value;
  };
  const s = getter;
  s.set = (newValue) => {
    const nextValue = typeof newValue === "function" ? newValue(value) : newValue;
    if (Object.is(value, nextValue)) return;
    value = nextValue;
    for (const callback of subscribers) {
      try {
        callback(value);
      } catch (error) {
        console.error("Signal subscriber error:", error);
      }
    }
  };
  s.subscribe = (callback) => {
    subscribers.add(callback);
    return () => subscribers.delete(callback);
  };
  s.peek = () => value;
  return s;
}
function computed(fn) {
  let value;
  let stale = true;
  const subscribers = /* @__PURE__ */ new Set();
  const dependencies = /* @__PURE__ */ new Set();
  let liveSubscriptions = [];
  function trigger() {
    if (!stale) {
      stale = true;
      for (const callback of subscribers) {
        try {
          callback(value);
        } catch (error) {
          console.error("Computed subscriber error:", error);
        }
      }
    }
  }
  function recompute() {
    for (const unsubscribe of liveSubscriptions) unsubscribe();
    liveSubscriptions = [];
    dependencies.clear();
    const previous = activeComputation;
    activeComputation = c;
    try {
      value = fn();
    } finally {
      activeComputation = previous;
    }
    for (const dep of dependencies) {
      liveSubscriptions.push(dep.subscribe(trigger));
    }
    stale = false;
    return value;
  }
  const c = (() => {
    return stale ? recompute() : value;
  });
  c._deps = dependencies;
  c.subscribe = (callback) => {
    subscribers.add(callback);
    return () => subscribers.delete(callback);
  };
  c.peek = () => stale ? recompute() : value;
  return c;
}
function effect(fn) {
  let cleanup;
  let stale = true;
  let liveSubscriptions = [];
  let disposed = false;
  const run = () => {
    if (!stale || disposed) return;
    stale = false;
    const tracker = { _deps: /* @__PURE__ */ new Set() };
    const previous = activeComputation;
    activeComputation = tracker;
    try {
      if (cleanup) {
        try {
          cleanup();
        } catch (e) {
          console.error("Effect cleanup error:", e);
        }
      }
      cleanup = fn();
    } finally {
      activeComputation = previous;
    }
    for (const unsubscribe of liveSubscriptions) unsubscribe();
    liveSubscriptions = [];
    for (const dep of tracker._deps) {
      liveSubscriptions.push(dep.subscribe(run));
    }
  };
  run();
  return () => {
    disposed = true;
    if (cleanup) {
      try {
        cleanup();
      } catch (e) {
        console.error("Effect cleanup error:", e);
      }
      cleanup = void 0;
    }
    for (const unsubscribe of liveSubscriptions) unsubscribe();
    liveSubscriptions = [];
  };
}
function createStore(initialState) {
  const signals = {};
  for (const key of Object.keys(initialState)) {
    signals[key] = signal(initialState[key]);
  }
  return {
    get: (key) => signals[key](),
    set: (key, value) => {
      signals[key].set(value);
    },
    subscribe: (key, callback) => {
      return signals[key].subscribe(callback);
    },
    peek: (key) => signals[key].peek(),
    keys: () => Object.keys(signals),
    values: () => Object.values(signals).map((s) => s()),
    entries: () => Object.entries(signals).map(([k, s]) => [k, s()])
  };
}
var batchDepth = 0;
var batchedUpdates = [];
function batch(fn) {
  batchDepth++;
  try {
    fn();
  } finally {
    batchDepth--;
    if (batchDepth === 0) {
      const updates = [...batchedUpdates];
      batchedUpdates.length = 0;
      for (const update of updates) {
        update();
      }
    }
  }
}
function reactiveArray(initial = []) {
  const signal_ = signal([...initial]);
  const arr = new Proxy([...initial], {
    get(target, prop) {
      if (prop === "push") {
        return (...items) => {
          const newLength = target.push(...items);
          signal_.set([...target]);
          return newLength;
        };
      }
      if (prop === "pop") {
        return () => {
          const result2 = target.pop();
          signal_.set([...target]);
          return result2;
        };
      }
      if (prop === "shift") {
        return () => {
          const result2 = target.shift();
          signal_.set([...target]);
          return result2;
        };
      }
      if (prop === "unshift") {
        return (...items) => {
          const newLength = target.unshift(...items);
          signal_.set([...target]);
          return newLength;
        };
      }
      if (prop === "splice") {
        return (start, deleteCount, ...items) => {
          const result2 = target.splice(start, deleteCount, ...items);
          signal_.set([...target]);
          return result2;
        };
      }
      if (prop === "sort") {
        return (compareFn) => {
          target.sort(compareFn);
          signal_.set([...target]);
          return arr;
        };
      }
      if (prop === "reverse") {
        return () => {
          target.reverse();
          signal_.set([...target]);
          return arr;
        };
      }
      if (prop === "filter") {
        return (callback) => {
          return reactiveArray(target.filter(callback));
        };
      }
      if (prop === "map") {
        return (callback) => {
          return reactiveArray(target.map(callback));
        };
      }
      if (prop === "forEach") {
        return (callback) => {
          target.forEach(callback);
        };
      }
      if (prop === "find") {
        return (callback) => {
          return target.find(callback);
        };
      }
      if (prop === "findIndex") {
        return (callback) => {
          return target.findIndex(callback);
        };
      }
      if (prop === "subscribe") {
        return signal_.subscribe;
      }
      if (prop === "length") {
        return target.length;
      }
      if (prop === Symbol.iterator) {
        return target[Symbol.iterator].bind(target);
      }
      if (typeof prop === "string" && /^\d+$/.test(prop)) {
        return target[parseInt(prop)];
      }
      return target[prop];
    },
    set(target, prop, value) {
      if (typeof prop === "string" && /^\d+$/.test(prop)) {
        target[parseInt(prop)] = value;
        signal_.set([...target]);
        return true;
      }
      if (prop === "_signal") {
        target[prop] = value;
        return true;
      }
      return false;
    }
  });
  arr._signal = signal_;
  return arr;
}
function createPersistedStore(key, initialState) {
  const store2 = createStore(initialState);
  try {
    const saved = localStorage.getItem(key);
    if (saved) {
      const parsed = JSON.parse(saved);
      for (const key2 of Object.keys(parsed)) {
        if (key2 in store2) {
          store2.set(key2, parsed[key2]);
        }
      }
    }
  } catch (e) {
    console.warn(`Failed to load persisted store ${key}:`, e);
  }
  for (const key2 of Object.keys(initialState)) {
    store2.subscribe(key2, (value) => {
      try {
        const current = store2.entries().reduce((acc, [k, v]) => {
          acc[k] = v;
          return acc;
        }, {});
        localStorage.setItem(key2, JSON.stringify(current));
      } catch (e) {
        console.warn(`Failed to save persisted store ${key2}:`, e);
      }
    });
  }
  return {
    ...store2,
    save: () => {
      try {
        const current = store2.entries().reduce((acc, [k, v]) => {
          acc[k] = v;
          return acc;
        }, {});
        localStorage.setItem(key, JSON.stringify(current));
      } catch (e) {
        console.warn(`Failed to save persisted store ${key}:`, e);
      }
    },
    load: () => {
      try {
        const saved = localStorage.getItem(key);
        if (saved) {
          const parsed = JSON.parse(saved);
          for (const key2 of Object.keys(parsed)) {
            if (key2 in store2) {
              store2.set(key2, parsed[key2]);
            }
          }
        }
      } catch (e) {
        console.warn(`Failed to load persisted store ${key}:`, e);
      }
    }
  };
}

// web/static/features/projects/detail.js
var projectDetail = signal(null);
var isLoading = signal(false);
var members = signal([]);
var invites = signal([]);
var persistent = signal([]);
var extensionRules = signal([]);
var EXTENSION_RULES = ["persistent", "project", "exclude"];
var EXTENSION_RULE_LABELS = {
  persistent: "Persistente",
  project: "Proyecto",
  exclude: "Excluir"
};
function ruleForDisplay(rule) {
  return rule === "include" || rule === "project" ? "project" : rule;
}
function ruleForWrite(rule) {
  return rule === "project" ? "include" : rule;
}
async function initProjectDetail(projectId) {
  await loadProjectDetail(projectId);
  await loadMembers(projectId);
  await loadInvites(projectId);
  await loadPersistent(projectId);
  await loadExtensionRules(projectId);
  events.on(EventType.PROJECT_UPDATED, async (data) => {
    if (data.projectId === projectId) await loadProjectDetail(projectId);
  });
  events.on(EventType.PROJECT_MEMBER_ADDED, async (data) => {
    if (data.projectId === projectId) await loadMembers(projectId);
  });
  events.on(EventType.PROJECT_MEMBER_REMOVED, async (data) => {
    if (data.projectId === projectId) await loadMembers(projectId);
  });
}
async function loadProjectDetail(projectId) {
  isLoading.set(true);
  try {
    const data = await projectsApi.get(projectId);
    projectDetail.set(data);
  } catch (error) {
    console.error("Failed to load project detail:", error);
  } finally {
    isLoading.set(false);
  }
}
async function loadMembers(projectId) {
  try {
    const data = await projectsApi.members.list(projectId);
    members.set(data || []);
  } catch (error) {
    console.error("Failed to load members:", error);
  }
}
async function loadInvites(projectId) {
  try {
    const data = await projectsApi.invites.list(projectId);
    invites.set(data || []);
  } catch (error) {
    console.error("Failed to load invites:", error);
  }
}
async function loadPersistent(projectId) {
  try {
    const data = await projectsApi.persistent(projectId);
    persistent.set(data || []);
  } catch (error) {
    console.error("Failed to load persistent resources:", error);
  }
}
async function loadExtensionRules(projectId) {
  try {
    const data = await api.get(`/projects/exclusions?project_id=${projectId}&view=rules`);
    extensionRules.set(data || []);
  } catch (error) {
    console.error("Failed to load extension rules:", error);
  }
}
function buildExtensionRuleChips(persistentResources, rules) {
  const byExt = /* @__PURE__ */ new Map();
  for (const rule of rules || []) {
    const value = ruleForDisplay(rule.rule);
    if (EXTENSION_RULES.includes(value)) byExt.set(rule.ext, value);
  }
  for (const resource of persistentResources || []) {
    const path = resource.resource_path || resource.path || "";
    const dot = String(path).lastIndexOf(".");
    if (dot <= 0) continue;
    const ext = String(path).slice(dot).toLowerCase();
    if (!byExt.has(ext)) byExt.set(ext, ruleForDisplay("include"));
  }
  const rulesByExt = new Map((rules || []).map((rule) => [rule.ext, rule]));
  return [...byExt.entries()].sort(([a], [b]) => a.localeCompare(b)).map(([ext, rule]) => {
    const stored = rulesByExt.get(ext);
    const source = !stored ? "derived" : stored.source === "global" ? "global" : "project";
    return {
      ext,
      rule,
      configured: source === "project",
      source,
      chips: EXTENSION_RULES.map((value) => ({
        value,
        label: EXTENSION_RULE_LABELS[value],
        selected: value === rule
      }))
    };
  });
}
function getProjectDetail() {
  return projectDetail;
}
function getIsLoading() {
  return isLoading;
}
function getMembers() {
  return members;
}
function getInvites() {
  return invites;
}
function getPersistent() {
  return persistent;
}
function getExtensionRules() {
  return extensionRules;
}
var rulesProjectId = null;
var rulesContainer = null;
var pendingRules = /* @__PURE__ */ new Set();
var pendingReset = false;
var rulesError = "";
function escapeChip(value) {
  return String(value).replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;"
  })[ch]);
}
function repaintRules() {
  if (rulesContainer && rulesProjectId !== null) renderExtensionRuleChips(rulesProjectId, rulesContainer);
}
function renderExtensionRuleChips(projectId, container) {
  rulesProjectId = projectId;
  if (container) rulesContainer = container;
  const target = container || rulesContainer;
  if (!target) return;
  const rows = buildExtensionRuleChips(persistent(), extensionRules()).map(({ ext, chips, configured, source }) => {
    const safeExt = escapeChip(ext);
    const pending = pendingRules.has(ext) || pendingReset;
    const buttons = chips.map((option) => {
      const pressed = option.selected ? "true" : "false";
      return `<button type="button" class="btn btn-secondary btn-sm ext-rule-chip${option.selected ? " selected" : ""}" data-rule-action="set" data-ext="${safeExt}" data-rule="${escapeChip(option.value)}" aria-pressed="${pressed}"${pending ? ' disabled aria-disabled="true"' : ""}>${escapeChip(option.label)}</button>`;
    }).join("");
    const remove = configured ? `<button type="button" class="btn btn-secondary btn-sm ext-rule-remove" data-rule-action="remove" data-ext="${safeExt}"${pending ? ' disabled aria-disabled="true"' : ""}>Quitar regla</button>` : "";
    const origin = source === "global" ? '<span class="ext-rule-origin">General</span>' : "";
    const status = pendingRules.has(ext) ? '<span class="ext-rule-pending" role="status">Guardando\u2026</span>' : "";
    return `<div class="ext-rule-row${pending ? " pending" : ""}" data-ext="${safeExt}"><span class="ext-rule-ext">${safeExt}</span>${origin}<span class="ext-rule-chips">${buttons}${remove}</span>${status}</div>`;
  }).join("");
  const hasProjectRules = (extensionRules() || []).some((r) => r.source !== "global");
  const reset = hasProjectRules ? `<button type="button" class="btn btn-secondary btn-sm ext-rule-reset" data-rule-action="reset"${pendingReset ? ' disabled aria-disabled="true"' : ""}>${pendingReset ? "Restableciendo\u2026" : "Restablecer reglas"}</button>` : "";
  const error = rulesError ? `<p class="ext-rule-error" role="alert">${escapeChip(rulesError)}</p>` : "";
  target.innerHTML = `<div class="pd-sidebar-section ext-rules"><h4>Reglas por extensi\xF3n</h4><p class="ext-rule-hint">Persistente y Proyecto se sincronizan solos; Excluir deja el archivo fuera de la revisi\xF3n.</p>${error}${reset}<div class="ext-rule-list">${rows || '<p class="ext-rule-empty">No hay extensiones con reglas todav\xEDa.</p>'}</div></div>`;
  target.querySelectorAll("[data-rule-action]").forEach((node) => {
    node.addEventListener("click", () => {
      const button = node;
      void applyRuleAction(button.dataset.ext || "", button.dataset.rule || "", button.dataset.ruleAction || "");
    });
  });
}
async function applyRuleAction(ext, rule, action) {
  if (rulesProjectId === null) return;
  if (action === "set" && !EXTENSION_RULES.includes(rule)) return;
  if (action !== "set" && action !== "remove" && action !== "reset") return;
  if (action === "reset") {
    pendingReset = true;
  } else {
    pendingRules.add(ext);
  }
  rulesError = "";
  repaintRules();
  try {
    if (action === "remove") await deleteExtensionRule(rulesProjectId, ext);
    else if (action === "reset") await resetExtensionRules(rulesProjectId);
    else await setExtensionRule(rulesProjectId, ext, ruleForWrite(rule));
  } catch (error) {
    console.error("Failed to save extension rule:", error);
    rulesError = action === "reset" ? "No se pudieron restablecer las reglas. Int\xE9ntalo de nuevo." : "No se pudo guardar la regla. Int\xE9ntalo de nuevo.";
  } finally {
    pendingRules.delete(ext);
    pendingReset = false;
    repaintRules();
  }
}
async function initProjectDetailRules(projectId, container) {
  rulesProjectId = projectId;
  rulesContainer = container;
  pendingRules.clear();
  pendingReset = false;
  rulesError = "";
  await loadPersistent(projectId);
  await loadExtensionRules(projectId);
  renderExtensionRuleChips(projectId, container);
}
if (typeof window !== "undefined") {
  window.initProjectDetailRules = initProjectDetailRules;
}
async function addMember(projectId, data) {
  try {
    await projectsApi.members.add(projectId, data);
    await loadMembers(projectId);
  } catch (error) {
    console.error("Failed to add member:", error);
    throw error;
  }
}
async function updateMember(projectId, userId, data) {
  try {
    await projectsApi.members.update(projectId, userId, data);
    await loadMembers(projectId);
  } catch (error) {
    console.error("Failed to update member:", error);
    throw error;
  }
}
async function removeMember(projectId, userId) {
  try {
    await projectsApi.members.remove(projectId, userId);
    await loadMembers(projectId);
  } catch (error) {
    console.error("Failed to remove member:", error);
    throw error;
  }
}
async function createInvite(projectId, data) {
  try {
    await projectsApi.invites.create(projectId, data);
    await loadInvites(projectId);
  } catch (error) {
    console.error("Failed to create invite:", error);
    throw error;
  }
}
async function deleteInvite(projectId, inviteId) {
  try {
    await projectsApi.invites.delete(projectId, inviteId);
    await loadInvites(projectId);
  } catch (error) {
    console.error("Failed to delete invite:", error);
    throw error;
  }
}
async function addPersistent(projectId, data) {
  try {
    await api.post("/projects/persistent", { project_id: projectId, resource_path: data.resource_path, kind: data.kind });
    await loadPersistent(projectId);
  } catch (error) {
    console.error("Failed to add persistent resource:", error);
    throw error;
  }
}
async function setExtensionRule(projectId, ext, rule) {
  try {
    if (rule !== "include" && !EXTENSION_RULES.includes(rule)) throw new Error("invalid rule");
    await api.post("/projects/exclusions", { project_id: projectId, ext, rule });
    await loadExtensionRules(projectId);
  } catch (error) {
    console.error("Failed to save extension rule:", error);
    throw error;
  }
}
async function deleteExtensionRule(projectId, ext) {
  try {
    await api.delete(`/projects/exclusions?project_id=${projectId}&ext=${encodeURIComponent(ext)}`);
    await loadExtensionRules(projectId);
  } catch (error) {
    console.error("Failed to delete extension rule:", error);
    throw error;
  }
}
async function resetExtensionRules(projectId) {
  try {
    await api.delete(`/projects/exclusions?project_id=${projectId}&reset=1`);
    await loadExtensionRules(projectId);
  } catch (error) {
    console.error("Failed to reset extension rules:", error);
    throw error;
  }
}
async function updateProjectSettings(projectId, data) {
  try {
    await projectsApi.update(projectId, data);
    await loadProjectDetail(projectId);
  } catch (error) {
    console.error("Failed to update project:", error);
    throw error;
  }
}
async function lockProject(projectId) {
  return projectsApi.lock(projectId);
}
async function forceSyncProject(projectId) {
  return projectsApi.forceSync(projectId);
}
async function transferOwnership(projectId, newOwnerUserId) {
  return projectsApi.transferOwnership(projectId, newOwnerUserId);
}
function destroy() {
  projectDetail.set(null);
  isLoading.set(false);
  members.set([]);
  invites.set([]);
  persistent.set([]);
  extensionRules.set([]);
  pendingRules.clear();
  pendingReset = false;
  rulesError = "";
  rulesContainer = null;
}

// web/static/features/ui/app-tabs.js
var openTabs = [];
var activeTabId = null;
var tabStates = {};
function inboxDeps() {
  return {
    api: apiRaw,
    escapeHtml,
    shortContactDID,
    cancelParkingEntry,
    renderCancelButton,
    isCancellableParkingEntry,
    getParkingStateLabel,
    getParkingSourceLabel: getParkingEntryLabel,
    getParkingSourceBadge,
    renderCapacityWarning,
    loadDashboard,
    getServerMode: () => serverMode,
    getLastContactsCache: () => lastContactsCache
  };
}
function switchTab(tabId) {
  const prevTabId = activeTabId;
  if (prevTabId && tabStates[prevTabId] && prevTabId !== "dashboard" && prevTabId !== "conexion") {
    tabStates[prevTabId].currentProject = currentProject;
    tabStates[prevTabId].filesCurrentPath = filesCurrentPath;
  }
  document.querySelectorAll(".tab-content").forEach((el) => {
    el.classList.remove("active");
    el.hidden = true;
  });
  document.querySelectorAll(".tab-bar .tab").forEach((el) => {
    el.classList.remove("active");
    el.setAttribute("aria-selected", "false");
  });
  let content = document.querySelector(`[data-tab-content="${tabId}"]`);
  if (!content) {
    content = tabId.startsWith("project-remote-") ? createRemoteProjectTabContent(tabId) : createProjectTabContent(tabId);
  }
  if (content) {
    content.classList.add("active");
    content.hidden = false;
  }
  const tabBtn = document.querySelector(`.tab-bar .tab[data-tab="${tabId}"]`);
  if (tabBtn) {
    tabBtn.classList.add("active");
    tabBtn.setAttribute("aria-selected", "true");
  }
  if (prevTabId && prevTabId.startsWith("project-") && !tabId.startsWith("project-")) {
    stopPingStatusPolling();
  }
  activeTabId = tabId;
  if (tabStates[tabId]) {
    setCurrentProject(tabStates[tabId].currentProject);
    setFilesCurrentPath(tabStates[tabId].filesCurrentPath);
  } else {
    setCurrentProject(null);
    setFilesCurrentPath("/");
  }
  loadTabData(tabId);
  saveTabs();
}
function loadTabData(tabId) {
  if (tabId === "dashboard") {
    loadDashboard();
    refreshInboxBadge(inboxDeps());
    loadParkingInTransitPanel(inboxDeps());
    startParkingInTransitPolling(inboxDeps());
    if (serverMode) {
      loadPendingInboxPanel(inboxDeps());
      startInboxPolling(inboxDeps());
    }
  } else if (tabId === "conexion") {
    document.dispatchEvent(new CustomEvent("espejo:load-connections-data"));
  } else if (tabId === "actividad") {
  } else if (tabId.startsWith("project-remote-")) {
    loadRemoteProjectTabData(tabId);
  } else {
    loadProjectTabData(tabId);
  }
}
function loadProjectExtensionRules(tabId) {
  const container = document.getElementById("rules-extension-content");
  if (!container) return;
  const projectId = parseInt(String(tabId).replace("project-", ""), 10);
  if (!Number.isFinite(projectId)) return;
  initProjectDetailRules(projectId, container);
}
function createProjectTabContent(tabId) {
  const container = document.getElementById("main-content");
  if (!container) return null;
  const projectId = tabId && tabId.startsWith("project-") ? parseInt(tabId.replace("project-", ""), 10) : null;
  const project = projectId && typeof store !== "undefined" && Array.isArray(store.projects) ? store.projects.find((p) => p.id === projectId) : null;
  const div = document.createElement("div");
  div.className = "tab-content";
  div.dataset.tabContent = tabId;
  div.id = `tab-content-${tabId}`;
  div.setAttribute("role", "tabpanel");
  div.setAttribute("aria-labelledby", `tab-${tabId}`);
  div.setAttribute("tabindex", "0");
  div.innerHTML = `
        <div class="project-detail-layout">
            <div class="pd-explorer">
                <div style="background:var(--surface);border:1px solid var(--border);border-radius:10px;padding:8px 10px;margin-bottom:8px;">
                    <div style="display:flex;flex-wrap:wrap;gap:6px;align-items:center;margin-bottom:4px;">
                        <h2 id="pd-name-${tabId}" style="margin:0;font-size:var(--fs-lg);"></h2>
                        <span style="display:inline-flex;gap:4px;align-items:center;">
                            <button class="btn btn-warning btn-sm" id="pd-btn-lock-${tabId}" data-lock-project="${project ? project.id : ""}" data-action="projects-lock" data-project-id="${project ? project.id : ""}" role="switch" aria-checked="false" title="Bloquear hasta sincronizar" style="padding:2px 8px;">\u{1F512} Bloquear</button>
                            <button class="btn btn-warning btn-sm" id="pd-btn-force-sync-${tabId}" data-action="projects-force-sync" data-tab-id="${tabId}" title="Enviar cambios" style="padding:2px 8px;">Enviar</button>
                            <div style="display:flex;align-items:center;gap:var(--space-2);" title="Enviar o quitar del servidor">
                                <button role="switch" aria-checked="false" class="dash-host-toggle dash-send-accent" id="pd-btn-send-server-${tabId}" data-send-server-project="${project ? project.id : ""}" data-locked="false" title="Enviar/Quitar del servidor" style="display:none;width:44px;height:24px;border-radius:12px;border:none;cursor:pointer;position:relative;padding:0;transition:background .2s;flex-shrink:0;"><span class="pd-server-switch-knob" style="position:absolute;top:2px;left:2px;width:20px;height:20px;border-radius:50%;background:#fff;transition:left .2s;box-shadow:0 1px 2px rgba(0,0,0,.3);"></span></button>
                                <span id="pd-send-server-label-${tabId}" style="font-size:var(--fs-xs);color:var(--text-secondary);white-space:nowrap;display:none;">Servidor</span>
                            </div>
                        </span>
                        <span style="margin-left:auto;display:inline-flex;gap:4px;align-items:center;">
                            <button class="btn btn-danger btn-sm" id="pd-btn-delete-${tabId}" data-action="projects-delete" title="Eliminar" style="padding:2px 8px;">Eliminar</button>
                        </span>
                    </div>
                    <div id="pd-meta-${tabId}" style="font-size:var(--fs-xs);color:var(--text-secondary);display:flex;flex-wrap:wrap;gap:var(--space-2);align-items:center;">
                        <span id="pd-desc-${tabId}"></span>
                    </div>
                    <div id="pd-storage-${tabId}" class="flex items-center gap-2" style="font-size:var(--fs-xs);color:var(--text-secondary);margin-top:2px;"></div>
                </div>
                <h3>Archivos</h3>
                <div style="display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin-bottom:8px;">
                    <span id="pd-breadcrumb-${tabId}" style="display:inline-flex;gap:4px;align-items:center;"></span>
                    <span style="margin-left:auto;display:flex;gap:6px;flex-wrap:wrap;align-items:center;background:var(--surface);border:1px solid var(--border);border-radius:10px;padding:4px 6px;">
                        <span style="font-size:var(--fs-xs);color:var(--text-secondary);font-weight:600;text-transform:uppercase;letter-spacing:0.04em;">Opciones</span>
                        <button class="btn btn-secondary btn-sm" id="pd-btn-exclusions-${tabId}" data-action="projects-exclusions" style="padding:2px 8px;">Exclusiones</button>
                        <button class="btn btn-secondary btn-sm" id="pd-btn-trash-${tabId}" data-action="projects-trash" style="padding:2px 8px;">Papelera</button>
                        <button class="btn btn-secondary btn-sm" id="pd-btn-persistent-${tabId}" data-action="projects-persistent" data-show-mark="1" style="padding:2px 8px;">Reglas</button>
                    </span>
                </div>
                <div class="explorer-toolbar" id="pd-explorer-toolbar-${tabId}" style="margin-bottom:8px;">
                    <div class="bulk-action-bar hidden" id="pd-bulk-bar-${tabId}" aria-label="Acciones en lote">
                        <div class="bulk-search" style="display:flex;align-items:center;gap:var(--space-2);">
                            <input type="text" class="bulk-search-input" id="pd-bulk-search-${tabId}" placeholder="Buscar en la selecci\xF3n" aria-label="Buscar entre los archivos seleccionados" autocomplete="off" data-bulk-search="1" data-tab-id="${tabId}">
                            <span class="bulk-search-count" id="pd-bulk-search-count-${tabId}" style="font-size:var(--fs-sm);color:var(--text-secondary);white-space:nowrap;"></span>
                        </div>
                        <span class="bulk-count" id="pd-bulk-count-${tabId}">0 seleccionados</span>
                        <div class="bulk-actions">
                            <button class="btn btn-secondary btn-sm" data-action="files-bulk-edit" data-tab-id="${tabId}">Editar</button>
                            <button class="btn btn-danger btn-sm" data-action="files-bulk-action" data-tab-id="${tabId}" data-bulk-action="delete">Eliminar</button>
                            <button class="btn btn-primary btn-sm" data-action="files-bulk-action" data-tab-id="${tabId}" data-bulk-action="persistent">Persistente</button>
                            <button class="btn btn-secondary btn-sm" data-action="files-bulk-action" data-tab-id="${tabId}" data-bulk-action="project_file">Proyecto</button>
                        </div>
                    </div>
                </div>
                <!-- Drop zone retirado: la gesti\xF3n de archivos se hace desde la carpeta de sync -->
                <div class="file-drop-overlay hidden" id="pd-drop-overlay-${tabId}">Suelta los archivos</div>
                <table class="table"><thead><tr><th><input type="checkbox" id="pd-check-all-${tabId}" data-action="files-toggle-select-all" data-tab-id="${tabId}" aria-label="Seleccionar todos"></th><th>Nombre</th><th>Tipo</th><th>Tama\xF1o</th><th>Fecha</th><th>Acciones</th></tr></thead><tbody id="pd-file-list-${tabId}"></tbody></table>
                <!-- 22.11-05 (D-06): Exclusiones y Papelera viven en sus ventanas
                     propias (toolbar Exclusiones/Papelera -> #exclusions-modal /
                     #trash-modal), nunca como secciones inline. -->
            </div>
            <aside class="pd-sidebar" id="pd-sidebar-${tabId}">
                <h3>Miembros</h3>
                <button class="btn btn-primary btn-sm" id="pd-btn-invite-${tabId}" data-action="projects-invite" style="padding:2px 8px;margin-bottom:6px;">Invitar miembro</button>
                <div id="pd-members-${tabId}" class="pd-sidebar-members" aria-label="Miembros del proyecto"></div>
                <!-- 23.19-fix (owner 2026-11-29): las reglas por extensi\xF3n se
                     funden en la ventana \xABReglas\xBB junto a los archivos
                     persistentes. La sidebar conserva solo miembros y cambios. -->
                <div class="pd-sidebar-cambios">
                    <button class="btn btn-primary w-full" id="pd-btn-cambios-${tabId}" data-action="projects-open-changes" data-project-id="${projectId}">\u2696\uFE0F Cambios</button>
                    <button class="btn btn-secondary w-full" id="pd-btn-corona-${tabId}" data-action="projects-crown" data-project-id="${projectId}" title="Transferir la propiedad a un colaborador">\u{1F451} Corona</button>
                </div>
            </aside>
        </div>
    `;
  container.appendChild(div);
  return div;
}
function createRemoteProjectTabContent(tabId) {
  const container = document.getElementById("main-content");
  if (!container) return null;
  const remoteId = parseInt(tabId.replace("project-remote-", ""), 10);
  const div = document.createElement("div");
  div.className = "tab-content";
  div.dataset.tabContent = tabId;
  div.id = `tab-content-${tabId}`;
  div.setAttribute("role", "tabpanel");
  div.setAttribute("aria-labelledby", `tab-${tabId}`);
  div.setAttribute("tabindex", "0");
  div.innerHTML = `
        <div class="project-detail-layout">
            <div class="pd-explorer">
                <h2 id="rp-name-${tabId}"></h2>
                <p id="rp-server-${tabId}" class="dash-card-meta"></p>
                <p id="rp-local-${tabId}" class="dash-card-meta"></p>
                <div id="rp-conn-${tabId}" class="dash-card-meta">Estado de conexi\xF3n: ver bloques de conexi\xF3n del dashboard.</div>
                <div class="toolbar">
                    <button class="btn btn-primary btn-sm" id="rp-btn-push-${tabId}" data-action="projects-remote-push" data-remote-id="${remoteId}">Enviar cambios</button>
                    <button class="btn btn-secondary btn-sm" id="rp-btn-pull-${tabId}" data-action="projects-remote-pull" data-remote-id="${remoteId}">Actualizar / Recibir</button>
                    <button class="btn btn-secondary btn-sm" id="rp-btn-review-${tabId}" data-action="projects-remote-review" data-remote-id="${remoteId}" title="Revisar cambios con el propietario en el sentenciador">\u2696\uFE0F Revisar</button>
                    <button class="btn btn-secondary btn-sm" id="rp-btn-backup-${tabId}" data-action="projects-remote-backup" data-remote-id="${remoteId}">Copias</button>
                </div>
                <div style="margin-top:var(--space-3);display:flex;gap:var(--space-2);flex-wrap:wrap;">
                    <button class="btn btn-secondary btn-sm" id="rp-btn-relocate-${tabId}" data-action="projects-remote-relocate" data-remote-id="${remoteId}">Cambiar ubicaci\xF3n</button>
                    <button class="btn btn-danger btn-sm" id="rp-btn-remove-${tabId}" data-action="projects-remote-remove" data-remote-id="${remoteId}">Quitar conexi\xF3n</button>
                </div>
            </div>
        </div>
    `;
  container.appendChild(div);
  return div;
}
function renderRemoteProjectTab(tabId, rp) {
  const remoteId = parseInt(tabId.replace("project-remote-", ""), 10);
  const title = (rp.project_name || "").trim() || `Proyecto remoto #${rp.project_id}`;
  const nameEl = document.getElementById(`rp-name-${tabId}`);
  const serverEl = document.getElementById(`rp-server-${tabId}`);
  const localEl = document.getElementById(`rp-local-${tabId}`);
  if (nameEl) nameEl.textContent = title;
  if (serverEl) serverEl.textContent = `${rp.server_url || ""}${rp.revoked_at ? " \xB7 Revocado" : ""}`;
  if (localEl) localEl.textContent = rp.local_path ? `Carpeta local: ${rp.local_path}` : "Sin ubicaci\xF3n asignada";
  const hasSync = rp.local_path && !rp.revoked_at;
  ["push", "pull", "review", "backup"].forEach((k) => {
    const btn = document.getElementById(`rp-btn-${k}-${tabId}`);
    if (btn) btn.style.display = hasSync ? "" : "none";
  });
}
function addTabToBar(tab) {
  const bar = document.getElementById("tab-bar");
  if (!bar || document.querySelector(`.tab[data-tab="${tab.id}"]`)) return;
  const btn = document.createElement("button");
  btn.className = "tab";
  btn.dataset.tab = tab.id;
  btn.id = `tab-${tab.id}`;
  btn.setAttribute("role", "tab");
  btn.setAttribute("aria-controls", `tab-content-${tab.id}`);
  btn.setAttribute("aria-selected", "false");
  btn.onclick = () => switchTab(tab.id);
  const label = document.createElement("span");
  label.textContent = tab.label;
  btn.appendChild(label);
  if (tab.type === "project" || tab.type === "remote-project") {
    const close = document.createElement("button");
    close.className = "tab-close";
    close.innerHTML = "&times;";
    close.onclick = (e) => {
      e.stopPropagation();
      closeTab(tab.id);
    };
    btn.appendChild(close);
  }
  bar.appendChild(btn);
}
function removeTabFromBar(tabId) {
  const btn = document.querySelector(`.tab-bar .tab[data-tab="${tabId}"]`);
  if (btn) btn.remove();
}
function openProjectTab(id, name) {
  const existing = openTabs.find((t) => t.type === "project" && t.projectId === id);
  if (existing) {
    switchTab(existing.id);
    return;
  }
  const tab = { id: `project-${id}`, type: "project", label: name, projectId: id };
  openTabs.push(tab);
  tabStates[tab.id] = { currentProject: null, filesCurrentPath: "/" };
  addTabToBar(tab);
  switchTab(tab.id);
  saveTabs();
}
function openRemoteProjectTab(id, name) {
  const existing = openTabs.find((t) => t.type === "remote-project" && t.remoteId === id);
  if (existing) {
    switchTab(existing.id);
    return;
  }
  const tab = { id: `project-remote-${id}`, type: "remote-project", label: name, remoteId: id };
  openTabs.push(tab);
  tabStates[tab.id] = { remoteProject: null, filesCurrentPath: "/" };
  addTabToBar(tab);
  switchTab(tab.id);
  saveTabs();
}
function closeTab(tabId) {
  if (tabId === "dashboard" || tabId === "conexion") return;
  openTabs = openTabs.filter((t) => t.id !== tabId);
  delete tabStates[tabId];
  const content = document.querySelector(`[data-tab-content="${tabId}"]`);
  if (content) content.remove();
  removeTabFromBar(tabId);
  if (activeTabId === tabId) {
    const last = openTabs[openTabs.length - 1];
    switchTab(last ? last.id : "dashboard");
  }
  if (tabId.startsWith("project-")) {
    stopPingStatusPolling();
  }
  saveTabs();
}
function saveTabs() {
  try {
    const data = openTabs.map((t) => ({ id: t.id, type: t.type, label: t.label, projectId: t.projectId, remoteId: t.remoteId }));
    localStorage.setItem("espejosync_tabs", JSON.stringify(data));
    localStorage.setItem("espejosync_active_tab", activeTabId);
  } catch (_) {
  }
}
function loadTabs() {
  try {
    const raw = localStorage.getItem("espejosync_tabs");
    const savedActive = localStorage.getItem("espejosync_active_tab");
    if (raw) {
      const KNOWN_TAB_TYPES = ["project", "remote-project", "dashboard", "conexion", "actividad"];
      openTabs = JSON.parse(raw).filter((t) => t && KNOWN_TAB_TYPES.includes(t.type));
      openTabs.forEach((tab) => {
        addTabToBar(tab);
        if (tab.type === "project") {
          tabStates[tab.id] = { currentProject: null, filesCurrentPath: "/" };
        } else if (tab.type === "remote-project") {
          tabStates[tab.id] = { remoteProject: null, filesCurrentPath: "/" };
        }
      });
    }
    return savedActive && !savedActive.startsWith("sentenciador-") ? savedActive : "dashboard";
  } catch (_) {
    return "dashboard";
  }
}
function navigateTo(page) {
  switchTab(page);
}
function loadPageData(page) {
  loadTabData(page);
}

// web/static/features/sync/pending-invites.js
function isContactRequestShare(share) {
  return !!share && Number(share.project_id) === 0 && share.project_name === "Contacto";
}
function isOutgoingShare(share) {
  return !!share && share.direction === "out";
}
function isPendingShare(share) {
  return !!share && (share.status || "pending") === "pending";
}
function partitionPendingShares(shares) {
  const list = Array.isArray(shares) ? shares : [];
  const pending = list.filter(isPendingShare);
  return {
    contactRequests: pending.filter((s) => !isOutgoingShare(s) && isContactRequestShare(s)),
    incomingProjects: pending.filter((s) => !isOutgoingShare(s) && !isContactRequestShare(s)),
    outgoing: pending.filter(isOutgoingShare)
  };
}
function outgoingRequestForDid(shares, did) {
  const target = String(did || "").trim();
  if (!target) return null;
  const list = Array.isArray(shares) ? shares : [];
  for (const s of list) {
    if (!isOutgoingShare(s) || !isPendingShare(s)) continue;
    if (String(s && s.to_did || "").trim() === target) return s;
  }
  return null;
}
function outgoingStatusChanges(previous, next) {
  const prev = /* @__PURE__ */ new Map();
  for (const s of Array.isArray(previous) ? previous : []) {
    if (isOutgoingShare(s)) prev.set(Number(s.id), s.status || "pending");
  }
  const changed = [];
  for (const s of Array.isArray(next) ? next : []) {
    if (!isOutgoingShare(s)) continue;
    const before = prev.get(Number(s.id));
    const after = s.status || "pending";
    if (before === "pending" && after !== "pending") changed.push(s);
  }
  return changed;
}

// web/static/features/sync/transfer-actions.js
async function pushRemoteChanges(id) {
  const ctl = new AbortController();
  transferAborts.set(String(id), ctl);
  try {
    const ok = await ConfirmationModal.show("Enviar tus cambios locales al propietario para revisi\xF3n?");
    if (!ok) {
      renderTransferPanelState(transferStore.state);
      return;
    }
    showTransferToast(id, "push");
    let transferResult = null;
    try {
      const changes = await collectLocalChanges(id);
      const pushResp = await apiRaw(`/api/remote-projects/push?id=${id}`, { method: "POST", timeout: 0, signal: ctl.signal });
      if (pushResp.ok) {
        const data = await pushResp.json().catch(() => ({}));
        const count = data.count != null ? data.count : changes ? changes.length : 0;
        const stateLabel = getParkingStateLabel({ ...data, state: data.state || "parked" });
        showToast(`${count} cambios: ${stateLabel}`, "info");
        transferResult = {
          status: pushResp.status,
          httpStatus: pushResp.status,
          phase: "push",
          responseStatus: typeof data.status === "string" ? data.status : ""
        };
        if (pushResponseIndicatesCompletion(pushResp, data)) transferResult.ok = true;
        await loadRemoteProjects();
        await refreshPendingState();
      } else {
        const err = await pushResp.json().catch(() => ({}));
        transferResult = {
          error: err.error || pushResp.statusText || String(pushResp.status || ""),
          status: pushResp.status,
          httpStatus: pushResp.status,
          phase: "push"
        };
        showToast("Error al enviar: " + (err.error || pushResp.status), "error");
      }
    } catch (e) {
      transferResult = { error: e.message || "Error de conexi\xF3n", phase: "push" };
      showToast("Error de conexi\xF3n: " + e.message, "error");
    } finally {
      await hideTransferToast(id, transferResult || { error: "No se pudo completar la transferencia.", phase: "push" }, "push");
    }
  } finally {
    if (transferAborts.get(String(id)) === ctl) transferAborts.delete(String(id));
  }
}
async function pullRemoteChanges(id) {
  const ctl = new AbortController();
  transferAborts.set(String(id), ctl);
  try {
    showTransferToast(id, "pull");
    let transferResult = null;
    try {
      const resp = await apiRaw(`/api/remote-projects/pull?id=${id}&force=1`, { method: "POST", timeout: 0, signal: ctl.signal });
      if (resp.ok) {
        transferResult = { ok: true, status: resp.status, httpStatus: resp.status, phase: "pull" };
        const data = await resp.json();
        showToast(data.message || "Proyecto actualizado", "success");
        if (data.collaborator_changes && Array.isArray(data.collaborator_changes) && data.collaborator_changes.length > 0) {
          showToast(`Tienes ${data.collaborator_changes.length} cambio(s) pendiente(s) del colaborador para revisar`, "info");
        }
        try {
          showSyncCompletedToast("pull", id);
        } catch (e) {
        }
        await loadRemoteProjects();
        emitIncomingChanges(id, []);
      } else {
        const err = await resp.json().catch(() => ({}));
        transferResult = {
          error: err.error || resp.statusText || String(resp.status || ""),
          status: resp.status,
          httpStatus: resp.status,
          phase: "pull"
        };
        showToast("Error al actualizar: " + (err.error || resp.status), "error");
      }
    } catch (e) {
      transferResult = { error: e.message || "Error de conexi\xF3n", phase: "pull" };
      showToast("Error de conexi\xF3n: " + e.message, "error");
    } finally {
      hideTransferToast(id, transferResult || { error: "No se pudo completar la transferencia.", phase: "pull" }, "pull");
    }
  } finally {
    if (transferAborts.get(String(id)) === ctl) transferAborts.delete(String(id));
  }
}
async function restoreBackup(id, projectId) {
  if (!await ConfirmationModal.show("Restaurar esta copia sobre el archivo actual?")) return;
  try {
    const resp = await apiRaw("/api/remote-projects/backups/restore", {
      method: "POST",
      body: JSON.stringify({ id })
    });
    if (resp.ok) {
      const data = await resp.json();
      showToast(data.message || "Copia restaurada", "success");
      await loadBackupList(projectId);
      await loadRemoteProjects();
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast("Error al restaurar: " + (err.error || resp.status), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
async function resendCopiaAsNewChange(backupId, projectId, path) {
  if (!await ConfirmationModal.show(`Reenviar esta copia como cambio nuevo? Se restaurar\xE1 \xAB${path || ""}\xBB en tu espacio de trabajo. Tu versi\xF3n conservada no se borra.`)) return false;
  try {
    const resp = await apiRaw("/api/remote-projects/backups/restore", {
      method: "POST",
      body: JSON.stringify({ id: backupId })
    });
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      showToast("Error al restaurar: " + (err.error || resp.status), "error");
      return false;
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
    return false;
  }
  await pushRemoteChanges(projectId);
  return true;
}
async function downloadBackup(id) {
  try {
    const resp = await apiRaw(`/api/remote-projects/backups/download?id=${id}`);
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      showToast("Error al descargar: " + (err.error || resp.status), "error");
      return;
    }
    const blob = await resp.blob();
    const disposition = resp.headers.get("Content-Disposition") || "";
    const match = disposition.match(/filename="?([^";]+)"?/);
    const filename = match ? match[1] : `backup-${id}`;
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
async function cancelParkingEntry2(id, source) {
  const numericId = typeof id === "number" ? id : parseInt(id, 10);
  if (!Number.isFinite(numericId) || numericId <= 0) {
    showToast("No se pudo cancelar el env\xEDo", "error");
    return;
  }
  try {
    const resp = await apiRaw("/api/parking/cancel", {
      method: "POST",
      body: JSON.stringify({ id: numericId, source })
    });
    if (!resp || !resp.ok) {
      const err = resp ? await resp.json().catch(() => ({})) : {};
      showToast(err.error || "No se pudo cancelar el env\xEDo", "error");
      return;
    }
    showToast("Env\xEDo cancelado", "success");
    loadPendingShipments();
  } catch (e) {
    showToast("Error de conexi\xF3n al cancelar", "error");
  }
}
async function deleteBackup(id, projectId) {
  if (!await ConfirmationModal.show("Borrar esta copia de seguridad?")) return;
  try {
    const resp = await apiRaw("/api/remote-projects/backups/delete", {
      method: "POST",
      body: JSON.stringify({ id })
    });
    if (resp.ok) {
      showToast("Copia borrada", "success");
      await loadBackupList(projectId);
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast("Error al borrar: " + (err.error || resp.status), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
function pushResponseIndicatesCompletion(pushResp, data) {
  if (!pushResp || pushResp.ok !== true) return false;
  const responseStatus = Number(pushResp.status || 0);
  if (!Number.isFinite(responseStatus) || responseStatus < 200 || responseStatus >= 300) return false;
  if (responseStatus === 202) return false;
  const payload = data && typeof data === "object" && !Array.isArray(data) ? data : {};
  if (payload.status === "queued") return false;
  if (payload.error) return false;
  if (payload.transfer_completed === true || payload.transferCompleted === true) return true;
  if (payload.sync_push_received === true || payload.sync_push_completed === true) return true;
  if (payload.push_completed === true || payload.completed === true) return true;
  if (payload.status === "completed" || payload.status === "transfer_completed" || payload.status === "sync_push_received" || payload.status === "sync_push_completed") return true;
  return responseStatus === 200;
}
async function collectLocalChanges(remoteId) {
  try {
    const resp = await apiRaw(`/api/remote-projects/${remoteId}/local-changes`);
    if (!resp.ok) return [];
    const data = await resp.json();
    return data.changes || [];
  } catch (e) {
    console.warn("[collectLocalChanges] failed:", e);
    return [];
  }
}

// web/static/features/sync/close-guard.js
var CLOSE_GUARD_MESSAGE = "Hay transferencias en curso. Si cierras, se intentar\xE1 interrumpirlas. \xBFCerrar?";
function activeTransfersForClose(state) {
  const source = state && typeof state === "object" ? state : {};
  const out = [];
  const NON_BYTE_STATUSES = /* @__PURE__ */ new Set([
    "parked",
    "applied",
    "rejected",
    "expired",
    "completado",
    "fallido",
    "dismissed",
    "idle"
  ]);
  for (const [key, st] of Object.entries(source)) {
    if (!st || st.active !== true) continue;
    if (typeof st.status === "string" && NON_BYTE_STATUSES.has(st.status)) continue;
    const phase = st.phase;
    if (phase !== "push" && phase !== "pull" && phase !== "upload" && phase !== "download") continue;
    const hasEvidence = (Number(st.bytes) || 0) > 0 || Boolean(st.sawActive) || Boolean(st.actionResult);
    if (!hasEvidence) continue;
    out.push({
      id: key,
      rpId: st.rpId,
      source: st.source || "",
      direction: st.direction || "",
      session_id: st.session_id || "",
      phase,
      project_name: st.project_name || "",
      parked: Boolean(st.parked)
    });
  }
  return out;
}
function buildCloseGuardMessage(active) {
  const up = active.filter((t) => t.direction === "subiendo" || t.phase === "push" || t.phase === "upload").length;
  const down = active.filter((t) => t.direction === "bajando" || t.phase === "pull" || t.phase === "download").length;
  let msg = CLOSE_GUARD_MESSAGE;
  if (up || down) {
    msg = `Hay ${up} subida(s) y ${down} bajada(s) en curso. Si cierras, se intentar\xE1 interrumpirlas. \xBFCerrar?`;
  }
  return msg;
}
function interruptTransfers(active, deps) {
  const { abortTransfer, cancelParkingEntry: cancelParkingEntry4, showToast: showToast2 } = deps || {};
  for (const t of active) {
    const key = String(t.id);
    let interrupted = false;
    if (abortTransfer) {
      try {
        interrupted = Boolean(abortTransfer(key));
      } catch (_) {
        interrupted = false;
      }
    }
    if (interrupted) continue;
    if (cancelParkingEntry4 && t.parked) {
      const stored = typeof transferStore !== "undefined" && transferStore.state ? transferStore.state[String(t.id)] : void 0;
      const parkingId = stored && stored.rpId != null ? Number(stored.rpId) : t.rpId;
      if (Number.isFinite(parkingId) && parkingId > 0) {
        try {
          cancelParkingEntry4(parkingId, t.source || "");
        } catch (_) {
        }
        continue;
      }
    }
    if (showToast2) showToast2("No se pudo interrumpir la transferencia; el servidor sigue ejecut\xE1ndola.", "warning");
  }
}
function requestAppClose(message, deps) {
  const state = (deps && deps.state) ?? transferStore.state;
  const ConfirmationModalImpl = (deps && deps.ConfirmationModal) ?? ConfirmationModal;
  const interrupt = (deps && deps.interrupt) ?? interruptTransfers;
  const cancelParkingEntryImpl = (deps && deps.cancelParkingEntry) ?? cancelParkingEntry2;
  const showToastImpl = (deps && deps.showToast) ?? showToast;
  const active = activeTransfersForClose(state);
  if (!active || active.length === 0) return Promise.resolve(true);
  return ConfirmationModalImpl.show(message || buildCloseGuardMessage(active), {
    title: "Cerrar con transferencias en curso",
    confirmText: "Cerrar e interrumpir",
    cancelText: "Cancelar",
    variant: "danger"
  }).then((ok) => {
    if (!ok) return false;
    interrupt(active, {
      cancelParkingEntry: cancelParkingEntryImpl,
      showToast: showToastImpl,
      abortTransfer: (key) => {
        const ctl = transferAborts.get(key);
        if (ctl && !ctl.signal.aborted) {
          ctl.abort();
          transferAborts.delete(key);
          return true;
        }
        return false;
      }
    });
    return true;
  });
}
function guardCloseIntent() {
  const active = activeTransfersForClose(transferStore.state);
  if (!active || active.length === 0) return;
  for (const t of active) {
    const ctl = transferAborts.get(String(t.id));
    if (ctl && !ctl.signal.aborted) ctl.abort();
  }
}
function closeApp() {
  return requestAppClose(CLOSE_GUARD_MESSAGE, {
    state: transferStore.state,
    ConfirmationModal,
    interrupt: (active, d) => interruptTransfers(active, {
      abortTransfer: (key) => {
        const ctl = transferAborts.get(key);
        if (ctl && !ctl.signal.aborted) {
          ctl.abort();
          transferAborts.delete(key);
          return true;
        }
        return false;
      },
      cancelParkingEntry: (id, source) => cancelParkingEntry2(id, source),
      showToast
    })
  }).then((ok) => {
    if (ok) window.close();
    return ok;
  });
}
var closeGuardInstalled = false;
function installCloseGuard() {
  if (closeGuardInstalled) return;
  closeGuardInstalled = true;
  window.addEventListener("beforeunload", (e) => {
    if (activeTransfersForClose(transferStore.state).length === 0) return;
    const message = CLOSE_GUARD_MESSAGE;
    e.returnValue = message;
    e.preventDefault();
    return message;
  });
  window.addEventListener("pagehide", () => {
    guardCloseIntent();
  });
}

// web/static/features/sync/sync-actions.js
function actionEl(ev) {
  const t = ev && ev.target;
  return t && t.closest ? t.closest("[data-action]") : null;
}
function initSyncActions() {
  delegateActions(/* @__PURE__ */ new Map([
    ["act_73", () => acceptShare()],
    ["act_111", () => confirmRelocate()],
    ["act_134", () => changeProjectLocation()],
    ["sync-conflict-close", (ev) => {
      const el = actionEl(ev);
      const d = el && el.closest ? el.closest("[role=dialog]") : null;
      if (d) {
        releaseFocusTrap(d);
        d.remove();
      }
    }]
  ]));
  document.addEventListener("espejo:load-incoming-shares", () => {
    loadIncomingShares().catch(() => {
    });
  });
}
function showConflictModal(changeId, projectId, path, size, hash2) {
  const overlay = document.createElement("div");
  overlay.setAttribute("role", "dialog");
  overlay.setAttribute("aria-modal", "true");
  overlay.setAttribute("aria-labelledby", "conflict-modal-title");
  overlay.className = "conflict-modal-overlay";
  overlay.innerHTML = `
        <div class="conflict-modal-box">
            <div class="conflict-modal-header">
                <h3 id="conflict-modal-title">\u26A0 Conflicto detectado</h3>
                <button class="btn btn-ghost btn-sm" data-action="sync-conflict-close">\xD7</button>
            </div>
            <p class="conflict-modal-description">El archivo local <strong>${path}</strong> (${humanSize(size)}) ha sido modificado y difiere de la versi\xF3n entrante.</p>
            <p class="conflict-modal-hash">Hash local \u2260 Hash entrante (${hash2.substring(0, 16)}...)</p>
            
            <!-- Tabs -->
            <div class="conflict-tab-bar" role="tablist" aria-label="Resoluci\xF3n de conflicto">
                <button class="conflict-tab-btn active" role="tab" aria-selected="true" aria-controls="conflict-tab-resolve" id="tab-resolve" data-tab="resolve">Resolver</button>
                <button class="conflict-tab-btn" role="tab" aria-selected="false" aria-controls="conflict-tab-diff" id="tab-diff" data-tab="diff">Diff</button>
            </div>
            
            <!-- Resolver tab -->
            <div class="conflict-tab-content active" role="tabpanel" aria-labelledby="tab-resolve" id="conflict-tab-resolve" data-tab="resolve">
                <div class="conflict-actions">
                    <button class="btn btn-secondary btn-sm" data-testid="conflict-cancel-btn" data-action="cancel" data-change-id="${changeId}" data-project-id="${projectId}">Cancelar</button>
                    <button class="btn btn-warning btn-sm" data-testid="conflict-keep-both-btn" data-action="keep_both" data-change-id="${changeId}" data-project-id="${projectId}">Mantener ambos</button>
                    <button class="btn btn-primary btn-sm" data-testid="conflict-overwrite-btn" data-action="overwrite" data-change-id="${changeId}" data-project-id="${projectId}">Sobrescribir</button>
                </div>
            </div>
            
            <!-- Diff tab -->
            <div class="conflict-tab-content" role="tabpanel" aria-labelledby="tab-diff" id="conflict-tab-diff" data-tab="diff">
                <div id="conflict-diff-${changeId}" class="conflict-diff-container">
                    <p class="conflict-diff-placeholder">Cargando diff...</p>
                </div>
            </div>
        </div>
    `;
  document.body.appendChild(overlay);
  trapFocus(overlay);
  overlay.querySelectorAll(".conflict-tab-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      overlay.querySelectorAll(".conflict-tab-btn").forEach((b) => {
        b.classList.remove("active");
        b.setAttribute("aria-selected", "false");
      });
      btn.classList.add("active");
      btn.setAttribute("aria-selected", "true");
      const tab = btn.dataset.tab;
      overlay.querySelectorAll(".conflict-tab-content").forEach((c) => {
        c.classList.toggle("active", c.dataset.tab === tab);
      });
      if (tab === "diff") {
        loadConflictDiff(changeId, projectId);
      }
    });
  });
  overlay.addEventListener("click", (e) => {
    if (e.target === overlay) overlay.remove();
  });
}
function normalizeDiffPayload(data) {
  if (!data) return null;
  const inner = data.diff && typeof data.diff === "object" ? data.diff : data;
  const other = inner.incoming || inner.remote || null;
  return { inner, other };
}
function renderDiffInto(container, data) {
  const norm = normalizeDiffPayload(data);
  if (!norm) {
    container.innerHTML = renderEmptyState({ message: "Error cargando diff", hint: "El servidor no devolvi\xF3 contenido para comparar." });
    return;
  }
  const inner = norm.inner;
  if (inner.is_text && Array.isArray(inner.diff)) {
    container.innerHTML = '<div class="diff-container">' + inner.diff.map((line) => {
      const cls = line.type === "delete" ? "diff-line delete" : line.type === "insert" ? "diff-line insert" : "diff-line";
      const prefix = line.type === "delete" ? "\u2212" : line.type === "insert" ? "+" : " ";
      return `<div class="${cls}"><span class="diff-line-prefix">${prefix}</span>${escapeHtml(line.value)}</div>`;
    }).join("") + "</div>";
    return;
  }
  const l = inner.local;
  const o = norm.other;
  if (l && o) {
    container.innerHTML = `
            <table class="diff-meta-table">
                <thead><tr><th>Propiedad</th><th>Local</th><th>Entrante</th></tr></thead>
                <tbody>
                    <tr><td>Existe</td><td>${l.exists ? "S\xED" : "No"}</td><td>${o.exists === false ? "No" : "S\xED"}</td></tr>
                    <tr><td>Tama\xF1o</td><td>${l.exists ? humanSize(l.size) : "N/A"}</td><td>${o.size != null ? humanSize(o.size) : "N/A"}</td></tr>
                    <tr><td>Hash (SHA-256)</td><td style="font-family:monospace;font-size:var(--fs-xs);">${l.hash || "N/A"}</td><td style="font-family:monospace;font-size:var(--fs-xs);">${o.hash || "N/A"}</td></tr>
                    <tr><td>Acci\xF3n</td><td>\u2014</td><td>${escapeHtml(o.action || "")}</td></tr>
                </tbody>
            </table>
        `;
    return;
  }
  container.innerHTML = renderEmptyState({ message: "Error cargando diff", hint: "Formato de comparaci\xF3n no reconocido." });
}
async function loadConflictDiff(changeId, projectId) {
  const container = document.getElementById(`conflict-diff-${changeId}`);
  if (!container) return;
  try {
    const resp = await apiRaw(`/api/remote-projects/incoming/diff?id=${changeId}`);
    if (!resp.ok) throw new Error("Failed to load diff");
    renderDiffInto(container, await resp.json());
  } catch (e) {
    container.innerHTML = renderEmptyState({ message: "Error cargando diff", hint: e.message || "Error inesperado.", action: { variant: "outline", text: "Reintentar" } });
    const retryBtn = container.querySelector(".empty-state-action button");
    if (retryBtn) retryBtn.onclick = () => loadConflictDiff(changeId, projectId);
  }
}
async function loadPendingDiff(changeId, containerId) {
  const container = document.getElementById(containerId);
  if (!container) return;
  try {
    const resp = await apiRaw(`/api/sync/pending-diff?change_id=${changeId}`);
    if (!resp.ok) throw new Error("No se pudo cargar el diff");
    renderDiffInto(container, await resp.json());
  } catch (e) {
    container.innerHTML = renderEmptyState({ message: "Error cargando diff", hint: e.message || "Error inesperado.", action: { variant: "outline", text: "Reintentar" } });
    const retryBtn = container.querySelector(".empty-state-action button");
    if (retryBtn) retryBtn.onclick = () => loadPendingDiff(changeId, containerId);
  }
}
async function resolveConflict(changeId, projectId, resolution, btn) {
  const overlay = btn.closest(".conflict-modal-overlay");
  const originalText = btn.textContent;
  btn.textContent = "Procesando...";
  btn.disabled = true;
  try {
    const resp = await apiRaw("/api/remote-projects/incoming/decide", {
      method: "POST",
      body: JSON.stringify({
        id: changeId,
        decision: "accept",
        conflict_resolution: resolution
      })
    });
    if (resp.ok) {
      const data = await resp.json();
      showToast(data.message || "Conflicto resuelto", "success");
      releaseFocusTrap(overlay);
      overlay.remove();
      await loadRemoteProjects();
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast("Error: " + (err.error || resp.status), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  } finally {
    btn.textContent = originalText;
    btn.disabled = false;
  }
}
function showOwnerConflictModal(changeId, projectId, path) {
  const safePath = escapeHtml(path);
  const overlay = document.createElement("div");
  overlay.setAttribute("role", "dialog");
  overlay.setAttribute("aria-modal", "true");
  overlay.setAttribute("aria-labelledby", "owner-conflict-title");
  overlay.className = "conflict-modal-overlay";
  overlay.innerHTML = `
        <div class="conflict-modal-box">
            <div class="conflict-modal-header">
                <h3 id="owner-conflict-title">\u26A0 Conflicto con un cambio entrante</h3>
                <button class="btn btn-ghost btn-sm" data-action="sync-conflict-close">\xD7</button>
            </div>
            <p class="conflict-modal-description">
                Editaste <strong>${safePath}</strong> sin marcar el proyecto, y otra persona subi\xF3 otra versi\xF3n del mismo archivo.
                Elige qu\xE9 versi\xF3n conservar. <em>Mantener la m\xEDa</em> no espera la ventana de revisi\xF3n.
            </p>

            <div class="conflict-tab-bar" role="tablist" aria-label="Resoluci\xF3n de conflicto">
                <button class="conflict-tab-btn active" role="tab" aria-selected="true" aria-controls="owner-conflict-tab-merged" id="owner-tab-merged" data-otab="merged">Merge manual</button>
                <button class="conflict-tab-btn" role="tab" aria-selected="false" aria-controls="owner-conflict-tab-diff" id="owner-tab-diff" data-otab="diff">Diff</button>
            </div>

            <div class="conflict-tab-content active" role="tabpanel" aria-labelledby="owner-tab-merged" id="owner-conflict-tab-merged" data-otab="merged">
                <label for="owner-merge-${changeId}" style="display:block;margin-bottom:var(--space-2);font-size:var(--fs-sm);color:var(--text-secondary);">
                    Resultado de la fusi\xF3n (p\xE9galo y ed\xEDtalo aqu\xED):
                </label>
                <textarea id="owner-merge-${changeId}" rows="12" spellcheck="false"
                    style="width:100%;font-family:var(--font-mono,monospace);font-size:var(--fs-sm);padding:var(--space-2);border:1px solid var(--border);border-radius:var(--radius-md);background:var(--surface);color:var(--text);resize:vertical;"
                    aria-label="Contenido fusionado"></textarea>
                <p class="conflict-diff-placeholder" style="margin-top:var(--space-2);">
                    Se guardar\xE1 una copia de seguridad de tu versi\xF3n actual antes de escribir.
                </p>
                <div class="conflict-actions" style="margin-top:var(--space-3);">
                    <button class="btn btn-ghost btn-sm" data-action="cancel">Cancelar</button>
                    <button class="btn btn-secondary btn-sm" data-testid="owner-resolve-mine-btn" data-action="mine" data-change-id="${changeId}" data-project-id="${projectId}">Mantener la m\xEDa</button>
                    <button class="btn btn-warning btn-sm" data-testid="owner-resolve-theirs-btn" data-action="theirs" data-change-id="${changeId}" data-project-id="${projectId}">Aceptar la del colaborador</button>
                    <button class="btn btn-primary btn-sm" data-testid="owner-resolve-merged-btn" data-action="merged" data-change-id="${changeId}" data-project-id="${projectId}">Guardar merge manual</button>
                </div>
            </div>

            <div class="conflict-tab-content" role="tabpanel" aria-labelledby="owner-tab-diff" id="owner-conflict-tab-diff" data-otab="diff">
                <div id="owner-diff-${changeId}" class="conflict-diff-container">
                    <p class="conflict-diff-placeholder">Cargando diff...</p>
                </div>
            </div>
        </div>
    `;
  document.body.appendChild(overlay);
  trapFocus(overlay);
  apiRaw(`/api/sync/pending-diff?change_id=${changeId}`).then((r) => r.json()).then((data) => {
    const ta = overlay.querySelector(`#owner-merge-${changeId}`);
    if (!ta) return;
    if (data && typeof data.local_content === "string" && data.local_content) {
      ta.value = data.local_content;
    }
  }).catch(() => {
  });
  overlay.querySelectorAll(".conflict-tab-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      overlay.querySelectorAll(".conflict-tab-btn").forEach((b) => {
        b.classList.remove("active");
        b.setAttribute("aria-selected", "false");
      });
      btn.classList.add("active");
      btn.setAttribute("aria-selected", "true");
      const tab = btn.dataset.otab;
      overlay.querySelectorAll(".conflict-tab-content").forEach((c) => {
        c.classList.toggle("active", c.dataset.otab === tab);
      });
      if (tab === "diff") {
        loadPendingDiff(changeId, `owner-diff-${changeId}`);
      }
    });
  });
  overlay.addEventListener("click", (e) => {
    if (e.target === overlay) overlay.remove();
  });
}
async function resolveOwnerConflict(changeId, projectId, resolution, btn) {
  const overlay = btn.closest(".conflict-modal-overlay");
  const originalText = btn.textContent;
  btn.textContent = "Procesando...";
  btn.disabled = true;
  const payload = { project_id: projectId, change_id: changeId, resolution };
  if (resolution === "merged") {
    const ta = document.getElementById(`owner-merge-${changeId}`);
    payload.merged_content = ta ? ta.value : "";
  }
  try {
    const resp = await apiRaw("/api/sync/resolve", {
      method: "POST",
      body: JSON.stringify(payload)
    });
    if (resp.ok) {
      const data = await resp.json();
      showToast(data.message || "Conflicto resuelto", "success");
      if (overlay) overlay.remove();
      const changesModal = document.getElementById("changes-modal");
      if (changesModal && changesModal.classList.contains("active") && currentProject && currentProject.id === projectId) {
        const role = isOwnedByMe(currentProject) ? "owner" : "collaborator";
        document.dispatchEvent(new CustomEvent("espejo:reload-changes", { detail: { projectId: currentProject.id, role } }));
      }
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast("Error: " + (err.error || resp.status), "error");
      btn.textContent = originalText;
      btn.disabled = false;
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
    btn.textContent = originalText;
    btn.disabled = false;
  }
}
async function decideAllIncoming(id, decision) {
  const verb = decision === "accept" ? "Aceptar" : "Rechazar";
  const note = decision === "accept" ? " Los cambios en conflicto conservar\xE1n tu versi\xF3n local (copia de seguridad)." : " Los archivos entrantes en conflicto no se descargar\xE1n.";
  if (!await ConfirmationModal.show(`\xBF${verb} todos los cambios entrantes?${note}`)) return;
  try {
    const resp = await apiRaw("/api/remote-projects/incoming/decide-all", {
      method: "POST",
      body: JSON.stringify({ remote_project_id: id, decision })
    });
    if (resp.ok) {
      const data = await resp.json();
      showToast(data.message || `${verb}dos todos`, "success");
      await refreshPendingState();
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast("Error: " + (err.error || resp.status), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
  await loadRemoteProjects();
}
async function decideIncoming(id, decision = "accept") {
  try {
    const resp = await apiRaw("/api/remote-projects/incoming/decide", {
      method: "POST",
      body: JSON.stringify({ id, decision })
    });
    if (resp.ok) {
      const data = await resp.json();
      const applied = decision === "accept" && data && data.count > 0;
      if (applied) {
        showToast(data.message || "Cambio aceptado", "success");
      } else if (decision === "accept") {
        showToast(data.message || "Cambio aceptado (pendiente en el arbol)", "info");
      } else {
        showToast(data.message || "Cambio rechazado", "success");
      }
      await loadRemoteProjects();
      await refreshPendingState();
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast("Error: " + (err.error || resp.status), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
async function downloadIncoming(changeId, projectId) {
  try {
    const resp = await apiRaw("/api/remote-projects/incoming/download", {
      method: "POST",
      body: JSON.stringify({ id: changeId, project_id: projectId })
    });
    if (resp.ok) {
      const data = await resp.json();
      if (data && data.downloaded === true) {
        showToast(data.message || "Descarga completada", "success");
      } else {
        showToast(data.message || "Descarga recibida (pendiente de confirmaci\xF3n)", "info");
      }
      await loadRemoteProjects();
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast("Error: " + (err.error || resp.status), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
async function changeRemoteLocation(id) {
  let current = "";
  for (const tid of Object.keys(tabStates || {})) {
    const st = tabStates[tid];
    if (st && st.remoteProject && st.remoteProject.id === id) {
      current = st.remoteProject.local_path || "";
      break;
    }
  }
  openRelocateModal("remote", id, current);
}
async function changeProjectLocation() {
  if (!currentProject) return;
  openRelocateModal("own", currentProject.id, currentProject.storage_path || "");
}
var relocateTarget = null;
function openRelocateModal(kind, id, currentPath) {
  relocateTarget = { kind, id };
  const modal = document.getElementById("relocate-modal");
  if (!modal) return;
  const trigger = document.activeElement;
  const content = modal.querySelector(".modal-content");
  if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
  const input = document.getElementById("relocate-path");
  input.value = currentPath || "";
  const currentEl = document.getElementById("relocate-current");
  if (currentEl) currentEl.textContent = currentPath || "Sin ubicaci\xF3n asignada";
  setupServerPathPicker("relocate-path", "relocate-path-list", "relocate-path-mark", { allowMissing: true });
  modal.classList.add("active");
  trapFocus(modal);
  refreshBrowseSuggestions("relocate-path", "relocate-path-list", "relocate-path-mark");
  input.focus();
  input.select();
}
function confirmRelocate() {
  const input = document.getElementById("relocate-path");
  const location2 = input ? input.value.trim() : "";
  if (!location2) {
    showToast("Pega la nueva ruta donde mover\xE1s la carpeta", "warning");
    return;
  }
  showRelocationWarning(location2);
}
function showRelocationWarning(location2) {
  const name = currentProject && relocateTarget && relocateTarget.kind === "own" ? currentProject.name : "el proyecto";
  const overlay = document.createElement("div");
  overlay.className = "modal active";
  overlay.id = "relocation-warning-modal";
  overlay.setAttribute("role", "dialog");
  overlay.setAttribute("aria-modal", "true");
  overlay.setAttribute("aria-labelledby", "reloc-warn-title");
  overlay.innerHTML = `
        <div class="modal-content">
            <h3 id="reloc-warn-title">Cambiar ubicaci\xF3n del proyecto</h3>
            <p class="text-secondary text-sm">Se apuntar\xE1 ${escapeHtml(name)} a <code class="font-mono text-xs">${escapeHtml(location2)}</code>. <strong>No se mueve ning\xFAn fichero</strong>: solo cambia la ruta servida.</p>
            <p class="text-secondary text-sm"><strong>La app se va a cerrar. Mueve la carpeta a mano a la nueva ruta y vuelve a abrir EspejoSync.</strong></p>
            <div class="modal-actions">
                <button type="button" class="btn btn-secondary" data-action="cancel">Cancelar</button>
                <button type="button" class="btn btn-danger" data-action="confirm">Guardar y cerrar la app</button>
            </div>
        </div>`;
  document.body.appendChild(overlay);
  const onKey = (e) => {
    if (e.key === "Escape") {
      e.preventDefault();
      closeRelocationWarning(overlay);
    }
  };
  document.addEventListener("keydown", onKey);
  overlay.querySelector('[data-action="cancel"]').onclick = () => closeRelocationWarning(overlay);
  overlay.querySelector('[data-action="confirm"]').onclick = async () => {
    document.removeEventListener("keydown", onKey);
    overlay.remove();
    releaseFocusTrap(overlay);
    await doRelocate(location2);
  };
  trapFocus(overlay);
  overlay.querySelector('[data-action="cancel"]').focus();
}
function closeRelocationWarning(overlay) {
  if (!overlay) return;
  document.body.contains(overlay) && overlay.remove();
  releaseFocusTrap(overlay);
}
async function doRelocate(location2) {
  if (!relocateTarget) return;
  const { kind, id } = relocateTarget;
  try {
    const url = kind === "own" ? "/api/projects/location" : "/api/remote-projects";
    const body = kind === "own" ? { project_id: id, location: location2, relocate: true } : { id, local_path: location2, relocate: true };
    const resp = await apiRaw(url, { method: "PUT", body: JSON.stringify(body) });
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      showToast(err.error || "Error: " + resp.status, "error");
      return;
    }
    closeModal("relocate-modal");
    if (kind === "own" && currentProject && currentProject.id === id) {
      const data = await resp.json().catch(() => ({}));
      if (data.storage_path) currentProject.storage_path = data.storage_path;
    }
    const mayClose = await requestAppClose(CLOSE_GUARD_MESSAGE);
    if (!mayClose) return;
    try {
      await apiRaw("/api/app/close", { method: "POST", body: "{}" });
    } catch (e) {
    }
    showToast("Ubicaci\xF3n guardada. Cerrando la app para que muevas la carpeta\u2026", "info");
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  }
}
async function removeRemoteProject(id) {
  let preview = null;
  try {
    const resp = await apiRaw(`/api/remote-projects?inspect=${id}`);
    if (resp.ok) preview = await resp.json();
  } catch (e) {
  }
  const scope = await RemotePurgeModal.show(
    preview?.project_name,
    preview?.local_path,
    preview?.rows
  );
  if (!scope) return;
  try {
    const resp = await apiRaw(`/api/remote-projects?id=${id}&scope=${scope}`, { method: "DELETE" });
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      showToast(err.error || "Error al quitar el proyecto remoto (" + resp.status + ")", "error");
      return;
    }
    const data = await resp.json().catch(() => ({}));
    if (data.quarantined_to) {
      showToast("Proyecto quitado. La carpeta se ha apartado a: " + data.quarantined_to, "success");
    } else {
      showToast("Proyecto quitado y estado interno eliminado", "success");
    }
    await loadRemoteProjects();
  } catch (e) {
    showToast("Error al quitar proyecto remoto", "error");
  }
}
var lastIncomingSharesPayload = null;
async function loadIncomingShares() {
  try {
    const resp = await apiRaw("/api/network/shares");
    if (!resp.ok) return;
    const shares = await resp.json();
    const all = Array.isArray(shares) ? shares : [];
    const answered = outgoingStatusChanges(lastIncomingSharesPayload || [], all);
    lastIncomingSharesPayload = all;
    const pending = all.filter((s) => (s.status || "pending") === "pending");
    if (!pendingSharesStore.primed) {
      pending.forEach((s) => pendingSharesStore.seenIds.add(s.id));
      pendingSharesStore.primed = true;
    } else {
      const fresh = pending.filter((s) => !pendingSharesStore.seenIds.has(s.id));
      fresh.forEach((s) => {
        pendingSharesStore.seenIds.add(s.id);
        const label = s.direction === "out" ? "Solicitud enviada" : "Nueva invitaci\xF3n";
        showToast(`${label}: ${s.project_name || "Proyecto"} \u2014 ${s.from_name || "sin nombre"}`, "info");
      });
      if (fresh.length > 0) {
        const badge = document.getElementById("activity-badge");
        const cur = badge ? parseInt(badge.textContent, 10) || 0 : 0;
        updateActivityBadge(cur + fresh.length);
      }
    }
    const published = pendingSharesStore.setShares(pending);
    if (answered.length > 0) {
      answered.forEach((a) => {
        const accepted = a.status === "accepted";
        showToast(
          accepted ? "Tu contacto acept\xF3 la solicitud: ya est\xE1 verificado" : "Tu contacto rechaz\xF3 la solicitud",
          accepted ? "success" : "info"
        );
      });
      try {
        await loadContacts();
      } catch (e) {
      }
    }
    if (published && (answered.length > 0 || all.some((s) => s.direction === "out"))) {
      try {
        await loadDashboard();
      } catch (e) {
      }
    }
  } catch (e) {
  }
}
var acceptQueue = {
  queue: [],
  processing: false,
  enqueue(shareId, projectName) {
    return new Promise((resolve, reject) => {
      this.queue.push({ shareId, projectName, resolve, reject });
      this.process();
    });
  },
  async process() {
    if (this.processing || this.queue.length === 0) return;
    this.processing = true;
    while (this.queue.length > 0) {
      const { shareId, projectName, resolve, reject } = this.queue.shift();
      try {
        await acceptShareDirect(shareId, projectName);
        resolve();
      } catch (e) {
        reject(e);
      }
    }
    this.processing = false;
  }
};
function showAcceptShareModal(id, projectName, fromName) {
  if (serverMode) {
    acceptQueue.enqueue(id, projectName);
    return;
  }
  document.getElementById("accept-share-title").textContent = "Aceptar proyecto compartido";
  document.getElementById("accept-share-msg").textContent = `${projectName || "Proyecto"} \u2014 compartido por ${fromName || "otra instancia"}. Indica la carpeta local donde guardar la copia.`;
  document.getElementById("accept-share-local").value = "";
  document.getElementById("accept-share-modal").dataset.shareId = id;
  setupServerPathPicker("accept-share-local", "accept-share-local-list", "accept-share-local-mark");
  markBrowsePath("accept-share-local-mark", null, false);
  const acceptModal = document.getElementById("accept-share-modal");
  const acceptTrigger = document.activeElement;
  if (acceptTrigger && acceptTrigger.id && acceptModal) {
    const ac = acceptModal.querySelector(".modal-content");
    if (ac) ac.dataset.triggerId = acceptTrigger.id;
  }
  acceptModal.classList.add("active");
  trapFocus(acceptModal);
}
async function acceptShareDirect(shareId, projectName) {
  const isContactRequest = !projectName || projectName === "Contacto";
  if (!isContactRequest && !serverMode) {
    showAcceptShareModal(shareId, projectName, "");
    return;
  }
  try {
    let dataFolder = "";
    try {
      const dfResp = await apiRaw("/api/server/data-folder");
      if (dfResp.ok) {
        const df = await dfResp.json();
        dataFolder = df.path || "";
      }
    } catch (e) {
    }
    let localPath = "";
    if (!isContactRequest) {
      const safeName = (projectName || "Proyecto").replace(/[<>:"/\\|?*]/g, "_").trim() || "Proyecto";
      localPath = dataFolder ? dataFolder.replace(/[\/\\]+$/, "") + "/" + safeName : safeName;
      localPath = localPath.replace(/\\/g, "/");
      showToast("Aceptando invitaci\xF3n en carpeta de datos del servidor...", "info");
    } else {
      showToast("Aceptando solicitud de contacto...", "info");
    }
    const resp = await apiRaw("/api/network/shares/accept", {
      method: "POST",
      body: JSON.stringify({ share_id: shareId, local_path: localPath })
    });
    if (resp.ok) {
      const data = await resp.json();
      for (const w of data.warnings || []) {
        showToast(w, "warning");
      }
      showToast(data.message || "Proyecto a\xF1adido", "success");
      await loadIncomingShares();
      await loadRemoteProjects();
      await loadContacts();
      try {
        await loadServerDashboard();
      } catch (e) {
      }
      try {
        await loadDashboard();
      } catch (e) {
      }
      if (!isContactRequest) {
        try {
          const remoteId = await resolveRemoteIdByProject(data.project_id, localPath);
          pollAcceptPullProgress(remoteId, data.project_name);
        } catch (e) {
        }
      } else {
        showToast("Solicitud aceptada", "success");
        try {
          await loadContacts();
        } catch (e) {
        }
      }
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast("Error: " + (err.error || resp.status) + (err.detail ? "\n" + err.detail : ""), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
async function rejectShareDirect(shareId) {
  if (!serverMode) {
    showToast("Error: esta funci\xF3n solo est\xE1 disponible en modo servidor", "error");
    return;
  }
  try {
    const resp = await apiRaw("/api/network/shares/reject", {
      method: "POST",
      body: JSON.stringify({ share_id: shareId })
    });
    if (resp.ok) {
      const data = await resp.json();
      showToast(data.message || "Solicitud rechazada", "success");
      await loadIncomingShares();
      try {
        await loadServerDashboard();
      } catch (e) {
      }
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast("Error: " + (err.error || resp.status) + (err.detail ? "\n" + err.detail : ""), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
async function acceptShare() {
  const modal = document.getElementById("accept-share-modal");
  const shareId = parseInt(modal.dataset.shareId);
  const localPath = document.getElementById("accept-share-local").value.trim();
  if (!localPath) {
    showToast("Debes indicar una carpeta local", "warning");
    return;
  }
  try {
    const resp = await apiRaw("/api/network/shares/accept", {
      method: "POST",
      body: JSON.stringify({ share_id: shareId, local_path: localPath })
    });
    if (resp.ok) {
      const data = await resp.json();
      closeModal("accept-share-modal");
      for (const w of data.warnings || []) {
        showToast(w, "warning");
      }
      showToast(data.message || "Proyecto a\xF1adido", "success");
      await loadIncomingShares();
      await loadRemoteProjects();
      await loadContacts();
      try {
        await loadServerDashboard();
      } catch (e) {
      }
      try {
        await loadDashboard();
      } catch (e) {
      }
      try {
        const remoteId = await resolveRemoteIdByProject(data.project_id, localPath);
        pollAcceptPullProgress(remoteId, data.project_name);
      } catch (e) {
      }
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast("Error: " + (err.error || resp.status) + (err.detail ? "\n" + err.detail : ""), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
async function resolveRemoteIdByProject(ownerProjectId, localPath) {
  if (!ownerProjectId) return null;
  const resp = await apiRaw("/api/remote-projects");
  if (!resp.ok) return null;
  const rows = await resp.json().catch(() => []);
  const matches = (rows || []).filter((rp) => !rp.revoked_at && rp.project_id === ownerProjectId);
  if (matches.length === 0) return null;
  const exact = localPath ? matches.find((rp) => rp.local_path === localPath) : null;
  return (exact || matches[0]).id;
}
async function reloadAfterPollAccept() {
  try {
    const ar = await apiRaw("/api/activity?limit=20");
    if (ar.ok) {
      const data = await ar.json().catch(() => ({}));
      updateActivityBadge(data && data.unread || 0);
    }
  } catch (e) {
  }
  try {
    await loadIncomingShares();
    await loadRemoteProjects();
    await loadContacts();
    await loadServerDashboard();
  } catch (e) {
  }
}
function pollAcceptPullProgress(remoteId, projectName, phase) {
  if (!remoteId) return;
  void projectName;
  transferStore.startPolling(remoteId, phase || "pull");
  transferStore.onCompleteOnce(remoteId, reloadAfterPollAccept);
}
async function rejectShare(id) {
  if (!await ConfirmationModal.show("Rechazar esta invitaci\xF3n?")) return;
  try {
    const resp = await apiRaw("/api/network/shares/reject", {
      method: "POST",
      body: JSON.stringify({ share_id: id })
    });
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      showToast("Error: " + (err.error || resp.status), "error");
      return;
    }
    await loadIncomingShares();
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  }
}
function initConflictModalDelegation() {
  document.addEventListener("click", async (e) => {
    const target = e.target;
    const action = target.dataset.action;
    if (!action) return;
    const overlay = target.closest(".conflict-modal-overlay");
    if (!overlay) return;
    const changeId = parseInt(target.dataset.changeId || "0");
    const projectId = parseInt(target.dataset.projectId || "0");
    const originalText = target.textContent;
    target.textContent = "Procesando...";
    target.disabled = true;
    try {
      if (action === "cancel") {
        releaseFocusTrap(overlay);
        overlay.remove();
        return;
      }
      let endpoint;
      let body;
      if (overlay.querySelector("#conflict-modal-title")) {
        endpoint = "/api/remote-projects/incoming/decide";
        body = { id: changeId, decision: "accept", conflict_resolution: action };
      } else if (overlay.querySelector("#owner-conflict-title")) {
        await resolveOwnerConflict(changeId, projectId, action, target);
        return;
      } else {
        return;
      }
      const resp = await apiRaw(endpoint, {
        method: "POST",
        body: JSON.stringify(body)
      });
      if (resp.ok) {
        const data = await resp.json().catch(() => ({}));
        showToast(data.message || "Conflicto resuelto", "success");
        releaseFocusTrap(overlay);
        overlay.remove();
        await loadRemoteProjects();
        await loadDashboard();
      } else {
        const err = await resp.json().catch(() => ({}));
        showToast("Error: " + (err.error || resp.status), "error");
      }
    } catch (err) {
      showToast("Error de conexi\xF3n: " + err.message, "error");
    } finally {
      target.textContent = originalText;
      target.disabled = false;
    }
  });
}

// web/static/features/network/share-card.js
function pendingShareCardHtml(s, _legacyUnknownSender) {
  const id = Number(s && s.id || 0) || 0;
  const fromRaw = String(s && s.from_name || "").trim();
  const from = escapeText(fromRaw);
  const senderUnknown = !fromRaw;
  const isContactRequest = s && (s.isContactRequest || s.project_id === 0 && s.project_name === "Contacto");
  if (isContactRequest) {
    const status = String(s && s.status || "pending").toLowerCase();
    let stateLabel = "Pendiente";
    let showActions = true;
    if (status === "accepted") {
      stateLabel = "Aceptado";
      showActions = false;
    } else if (status === "rejected") {
      stateLabel = "Rechazado";
      showActions = false;
    } else if (status === "sent") {
      stateLabel = "Solicitud enviada";
      showActions = false;
    }
    const fromHtml = senderUnknown ? '<span class="badge-pending">origen desconocido</span>' : from;
    const actions = showActions ? `
                <div class="dash-card-actions">
                    <button class="btn btn-primary btn-sm dash-icon-btn" data-testid="accept-share-btn" data-accept-share="${id}" data-project-name="Contacto" data-from-name="${escapeAttr(s && s.from_name || "")}" title="Aceptar solicitud" aria-label="Aceptar solicitud">\u2713</button>
                    <span class="dash-action-sep" aria-hidden="true"></span>
                    <button class="btn btn-danger btn-sm dash-icon-btn" data-testid="reject-share-btn" data-reject-share="${id}" title="Rechazar solicitud" aria-label="Rechazar solicitud">\u2717</button>
                </div>` : "";
    return `
            <div class="contact-pending-share contact-request dash-card-head" data-share-id="${id}" style="padding:4px 0;">
                <div class="dash-card-head-main">
                    <div class="dash-card-identity">
                        <span class="contact-pending-share-title" style="font-weight:600;">Solicitud de contacto</span>
                    </div>
                    <div class="dash-card-status">
                        <span>De: ${fromHtml}</span>
                        <span class="contact-request-state">${escapeText(stateLabel)}</span>
                    </div>
                </div>
                ${actions}
            </div>`;
  }
  const project = escapeText(s && s.project_name || "Proyecto");
  const folder = escapeText(s && s.folder_path || "");
  return `
        <div class="contact-pending-share dash-card-head" data-share-id="${id}" style="padding:4px 0;">
            <div class="dash-card-head-main">
                <div class="dash-card-identity">
                    <span class="contact-pending-share-title" style="font-weight:600;" title="${project}">${project}</span>
                </div>
                <div class="dash-card-status">
                    <span>De: ${senderUnknown ? '<span class="badge-pending">origen desconocido</span>' : from}</span>
                    ${folder ? `<span title="${folder}">${folder}</span>` : ""}
                </div>
            </div>
            <div class="dash-card-actions">
                <button class="btn btn-primary btn-sm dash-icon-btn" data-testid="accept-share-btn" data-accept-share="${id}" data-project-name="${escapeAttr(s && s.project_name || "")}" data-from-name="${escapeAttr(s && s.from_name || "")}" title="Aceptar invitaci\xF3n" aria-label="Aceptar invitaci\xF3n">\u2713</button>
                <span class="dash-action-sep" aria-hidden="true"></span>
                <button class="btn btn-danger btn-sm dash-icon-btn" data-testid="reject-share-btn" data-reject-share="${id}" title="Rechazar invitaci\xF3n" aria-label="Rechazar invitaci\xF3n">\u2717</button>
            </div>
        </div>`;
}
function bindShareCardActions(root, onAccept, onReject) {
  if (!root || typeof root.querySelectorAll !== "function") return;
  root.querySelectorAll("[data-accept-share]").forEach((btn) => {
    btn.addEventListener(
      "click",
      () => onAccept(
        parseInt(btn.dataset.acceptShare, 10) || 0,
        btn.dataset.projectName || "",
        btn.dataset.fromName || ""
      )
    );
  });
  root.querySelectorAll("[data-reject-share]").forEach((btn) => {
    btn.addEventListener(
      "click",
      () => onReject(parseInt(btn.dataset.rejectShare, 10) || 0)
    );
  });
}

// web/static/features/sync/inbox-parking.js
var inboxPanelLoading = false;
var inboxPollingStarted = false;
var parkingPollingStarted = false;
function inboxEntryValue(entry, names) {
  if (!entry) return void 0;
  for (let i = 0; i < names.length; i++) {
    const value = entry[names[i]];
    if (value !== void 0 && value !== null) return value;
  }
  return void 0;
}
function formatInboxTimestamp(value) {
  if (!value) return "---";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return String(value);
  return d.toLocaleString("es-ES");
}
function renderPendingInboxEntries(entries, targetId = "pending-inbox-list") {
  const listEl = document.getElementById(targetId);
  if (!listEl) return;
  if (!Array.isArray(entries) || entries.length === 0) {
    listEl.innerHTML = '<div class="text-muted text-xs" style="padding:var(--space-2) 0;">Sin peticiones pendientes</div>';
    return;
  }
  const rows = entries.map((entry) => {
    const id = inboxEntryValue(entry, ["ID", "id"]);
    const projectId = inboxEntryValue(entry, ["ProjectID", "project_id"]);
    const kind = inboxEntryValue(entry, ["Kind", "kind"]);
    const status = inboxEntryValue(entry, ["Status", "status"]);
    const attempts = inboxEntryValue(entry, ["Attempts", "attempts"]);
    const createdAt = formatInboxTimestamp(inboxEntryValue(entry, ["CreatedAt", "created_at"]));
    return `<tr>
            <td>${escapeHtml(String(id !== void 0 ? id : "---"))}</td>
            <td>${escapeHtml(String(projectId !== void 0 ? projectId : "---"))}</td>
            <td>${escapeHtml(String(kind !== void 0 ? kind : "---"))}</td>
            <td>${escapeHtml(String(status !== void 0 ? status : "queued"))}</td>
            <td>${escapeHtml(String(attempts !== void 0 ? attempts : 0))}</td>
            <td>${escapeHtml(createdAt)}</td>
        </tr>`;
  }).join("");
  listEl.innerHTML = `<div class="table-wrap"><table class="table">
        <thead><tr><th>ID</th><th>Proyecto</th><th>Tipo</th><th>Estado</th><th>Intentos</th><th>Creado</th></tr></thead>
        <tbody>${rows}</tbody>
    </table></div>`;
}
async function loadPendingInboxPanel() {
  if (inboxPanelLoading) return;
  inboxPanelLoading = true;
  const listEl = document.getElementById("pending-inbox-list");
  try {
    const resp = await apiRaw("/api/sync/inbox?all=1");
    if (!resp || !resp.ok) throw new Error("HTTP " + (resp ? resp.status : "sin respuesta"));
    const entries = await resp.json().catch(() => null);
    renderPendingInboxEntries(entries, "pending-inbox-list");
  } catch (e) {
    console.warn("[loadPendingInboxPanel]", e);
    if (listEl) {
      listEl.innerHTML = '<div class="text-muted text-xs" style="padding:var(--space-2) 0;">No se pudieron cargar las peticiones pendientes.</div>';
    }
  } finally {
    inboxPanelLoading = false;
    refreshInboxBadge().catch(() => {
    });
  }
}
function startInboxPolling() {
  if (inboxPollingStarted) return;
  inboxPollingStarted = true;
  try {
    setInterval(() => {
      loadPendingInboxPanel().catch(() => {
      });
      refreshInboxBadge().catch(() => {
      });
    }, 3e4);
  } catch (e) {
    inboxPollingStarted = false;
    console.warn("[startInboxPolling]", e);
  }
}
function formatParkingTime(value) {
  if (!value) return "";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return value;
  return d.toLocaleString("es-ES", { dateStyle: "short", timeStyle: "short" });
}
var DEFERRED_PARKING_KIND_LABELS = Object.freeze({
  project_invite: "Invitaci\xF3n de proyecto",
  contact_request: "Solicitud de contacto",
  hosted_copy_revoked: "Copia alojada revocada",
  member_added: "Se ha unido un miembro"
});
function normalizeParkingKind(kind) {
  if (!kind) return "cambio";
  const label = DEFERRED_PARKING_KIND_LABELS[String(kind)];
  return label || String(kind);
}
function renderParkingEntry(e, options = {}) {
  const project = e.project_name || "Proyecto " + e.project_id;
  const sourceLabel = getParkingEntryLabel(e);
  const sourceBadge = getParkingSourceBadge(e);
  const kind = normalizeParkingKind(e.kind);
  const path = e.path ? " \xB7 " + escapeHtml(e.path) : "";
  const origin = e.origin ? " \xB7 " + escapeHtml(e.origin) : "";
  const attempts = e.attempts ? " \xB7 " + e.attempts + " intento(s)" : "";
  const dest = e.dest_did || e.recipient || "";
  const destText = dest ? " \xB7 Para: " + escapeHtml(shortContactDID(String(dest))) : "";
  const cancel = options.allowCancel !== false && isCancellableParkingEntry(e.source, e.state) ? renderCancelButton(e) : "";
  return `<div class="parking-row">
        <div class="parking-row-main">
            <div class="parking-row-title">${escapeHtml(project)} \xB7 ${escapeHtml(kind)}${path}</div>
            <div class="parking-row-meta">${escapeHtml(sourceLabel)}${origin}${destText}${attempts} \xB7 ${escapeHtml(formatParkingTime(e.created_at))}</div>
        </div>
        <div class="parking-side">
            <span class="badge ${sourceBadge}">${escapeHtml(getParkingStateLabel(e))}</span>
            ${cancel}
        </div>
    </div>`;
}
function setPendingShipmentsSummary(entries) {
  const panel = document.getElementById("pending-panel-modal");
  if (!panel) return;
  const toolbarText = panel.querySelector(".alerts-panel-toolbar p");
  if (!toolbarText) return;
  let summary = document.getElementById("pending-shipments-summary");
  if (!summary) {
    summary = document.createElement("span");
    summary.id = "pending-shipments-summary";
    summary.className = "text-secondary text-xs";
    toolbarText.appendChild(summary);
  }
  const rows = Array.isArray(entries) ? entries : [];
  const projects = new Set(rows.map((e) => {
    if (!e) return null;
    const projectId = e.project_id !== void 0 ? e.project_id : e.ProjectID;
    return e.project_name || e.ProjectName || (projectId !== void 0 ? "Proyecto " + projectId : null);
  }).filter(Boolean));
  summary.textContent = rows.length ? ` \xB7 ${rows.length} cambio(s) pendiente(s) en ${projects.size} proyecto(s)` : "";
}
async function fetchPendingShipmentSource(url) {
  const resp = await apiRaw(url);
  if (!resp || !resp.ok) throw new Error("HTTP " + (resp ? resp.status : "sin respuesta"));
  const data = await resp.json().catch(() => ({}));
  return Array.isArray(data) ? data : Array.isArray(data && data.entries) ? data.entries : [];
}
function normalizeInboxShipment(entry) {
  if (!entry || typeof entry !== "object") return null;
  const id = inboxEntryValue(entry, ["ID", "id", "raw_id"]);
  const projectId = inboxEntryValue(entry, ["ProjectID", "project_id"]);
  return {
    id: id !== void 0 && id !== null ? "inbox:" + id : void 0,
    raw_id: id,
    source: "pending_inbox",
    direction: "to_authority",
    state: inboxEntryValue(entry, ["Status", "status", "state"]),
    project_id: projectId,
    kind: inboxEntryValue(entry, ["Kind", "kind"]),
    attempts: inboxEntryValue(entry, ["Attempts", "attempts"]),
    created_at: inboxEntryValue(entry, ["CreatedAt", "created_at"]),
    dest_did: inboxEntryValue(entry, ["DestDID", "dest_did"]),
    origin: inboxEntryValue(entry, ["Actor", "MemberDID", "OriginDID", "origin"])
  };
}
function pendingShipmentKey(entry) {
  if (!entry || typeof entry !== "object") return null;
  const source = entry.source !== void 0 && entry.source !== null ? String(entry.source) : "";
  const id = entry.id !== void 0 && entry.id !== null ? String(entry.id) : entry.raw_id !== void 0 && entry.raw_id !== null ? String(entry.raw_id) : "";
  return source || id ? source + "\0" + id : null;
}
function dedupePendingShipments(entries) {
  const seen2 = /* @__PURE__ */ new Set();
  const merged = [];
  for (const entry of entries) {
    const key = pendingShipmentKey(entry);
    if (key !== null && seen2.has(key)) continue;
    if (key !== null) seen2.add(key);
    merged.push(entry);
  }
  return merged;
}
async function loadPendingShipments() {
  const list = document.getElementById("pending-shipments-list");
  if (!list) return;
  const serverMode4 = document.body.dataset.serverMode === "on";
  try {
    let entries;
    if (serverMode4) {
      const [inbox, parking] = await Promise.allSettled([
        fetchPendingShipmentSource("/api/sync/inbox?all=1"),
        fetchPendingShipmentSource("/api/parking?view=pending")
      ]);
      if (inbox.status === "rejected") console.warn("[loadPendingShipments] inbox", inbox.reason);
      if (parking.status === "rejected") console.warn("[loadPendingShipments] parking", parking.reason);
      if (inbox.status === "rejected" && parking.status === "rejected") {
        throw new Error("both pending sources failed");
      }
      const merged = [];
      if (inbox.status === "fulfilled") {
        for (const row of inbox.value) {
          const normalized = normalizeInboxShipment(row);
          if (normalized) merged.push(normalized);
        }
      }
      if (parking.status === "fulfilled") merged.push(...parking.value);
      entries = dedupePendingShipments(merged);
    } else {
      entries = await fetchPendingShipmentSource("/api/parking?view=pending");
    }
    const badge = document.getElementById("parking-badge");
    if (badge) {
      badge.textContent = String(entries.length);
      badge.classList.toggle("hidden", entries.length === 0);
    }
    setPendingShipmentsSummary(entries);
    if (!entries.length) {
      list.innerHTML = '<div class="empty-state"><span>No hay env\xEDos pendientes.</span></div>';
      return;
    }
    list.innerHTML = serverMode4 ? entries.map((e) => renderParkingEntry(e, { allowCancel: false })).join("") : entries.map((e) => renderParkingEntry(e, {})).join("");
    if (!serverMode4) {
      list.querySelectorAll(".parking-cancel-btn").forEach((btn) => {
        btn.addEventListener("click", () => {
          cancelParkingEntry2(btn.dataset.id, btn.dataset.source);
        });
      });
    }
  } catch (e) {
    console.warn("[loadPendingShipments]", e);
    setPendingShipmentsSummary([]);
    list.innerHTML = '<div class="empty-state"><span>No se pudieron cargar los env\xEDos pendientes.</span><button class="btn btn-secondary btn-sm" data-action="act_128">Reintentar</button></div>';
  }
}
function bindParkingCleanup() {
  const parkingCleanup = document.getElementById("parking-cleanup-btn");
  if (parkingCleanup && !parkingCleanup.dataset.bound) {
    parkingCleanup.dataset.bound = "1";
    parkingCleanup.addEventListener("click", async () => {
      try {
        const resp = await apiRaw("/api/parking/ack-fulfilled", { method: "POST", body: "{}" });
        if (resp.ok) {
          const data = await resp.json().catch(() => ({}));
          showToast(`Entradas entregadas limpiadas: ${data.acked || 0}.`, "success");
        } else {
          showToast("No se pudieron limpiar las entradas entregadas.", "error");
        }
      } catch (e) {
        showToast("No se pudieron limpiar las entradas entregadas.", "error");
      }
      await loadPendingShipments();
    });
  }
}
async function loadParkingInTransitPanel() {
  return loadPendingShipments();
}
async function refreshPendingState() {
  try {
    await loadPendingShipments();
  } catch (e) {
  }
  try {
    await loadDashboard();
  } catch (e) {
  }
}
function startParkingInTransitPolling() {
  if (parkingPollingStarted) return;
  parkingPollingStarted = true;
  try {
    setInterval(() => {
      loadPendingShipments().catch(() => {
      });
    }, 3e4);
  } catch (e) {
    parkingPollingStarted = false;
    console.warn("[startParkingInTransitPolling]", e);
  }
}
function openPendingPanel() {
  const panel = document.getElementById("pending-panel-modal");
  if (!panel) return;
  panel.dataset.triggerId = "btn-pendientes";
  panel.classList.remove("hidden");
  bindDialogClose("pending-panel-modal", handlePendingPanelClose);
  if (!panel.open) panel.showModal();
  loadPendingShipments();
  startParkingInTransitPolling();
  const closeBtn = panel.querySelector('button[data-action="act_127"]');
  if (closeBtn) closeBtn.focus();
}
function closePendingPanel() {
  const panel = document.getElementById("pending-panel-modal");
  if (panel && panel.open) panel.close();
}
function handlePendingPanelClose() {
  const panel = document.getElementById("pending-panel-modal");
  if (!panel) return;
  panel.classList.add("hidden");
  const triggerId = panel.dataset.triggerId;
  if (triggerId) {
    const trigger = document.getElementById(triggerId);
    if (trigger) trigger.focus();
  }
}
function openParkingPanel() {
  openPendingPanel();
}
function matchShareToContact(share, contacts) {
  const norm = (v) => (v || "").trim().toLowerCase();
  const sender = norm(share && share.from_name);
  if (!sender) return null;
  return (contacts || []).find((c) => norm(c.display_name) === sender) || null;
}
function renderPendingSharesInConexiones(pending) {
  const pend = partitionPendingShares(pending).contactRequests;
  const serverMode4 = serverMode;
  const colEl = document.getElementById("dash-peers");
  if (colEl && !colEl.closest("#dashboard-server-mode")?.classList.contains("hidden") && serverMode4) {
  }
  document.querySelectorAll(".contact-pending-share, .conexiones-pending-entry").forEach((el) => el.remove());
  if (pend.length === 0) return;
  if (serverMode4) {
    const srvContacts = document.getElementById("servidor-contacts");
    if (srvContacts) {
      pend.forEach((s) => {
        const c = matchShareToContact(s, lastContactsCache);
        const row = document.createElement("div");
        row.className = "dash-card connection-card contact-pending-share";
        row.dataset.shareId = s.id || 0;
        row.innerHTML = pendingShareCardHtml(s, !c);
        srvContacts.appendChild(row);
      });
      bindShareCardActions(
        srvContacts,
        (id, projectName, fromName) => {
          if (projectName === "Contacto") {
            acceptShareDirect(id, "");
          } else {
            showAcceptShareModal(id, projectName, fromName);
          }
        },
        (id) => rejectShareDirect(id)
      );
      return;
    }
    const srvDash = document.getElementById("dashboard-server-mode");
    if (srvDash && !srvDash.classList.contains("hidden")) {
      const srvContacts2 = document.getElementById("servidor-contacts");
      if (srvContacts2) {
        pend.forEach((s) => {
          const c = matchShareToContact(s, lastContactsCache);
          const row = document.createElement("div");
          row.className = "dash-card connection-card contact-pending-share";
          row.dataset.shareId = s.id || 0;
          row.innerHTML = pendingShareCardHtml(s, !c);
          srvContacts2.appendChild(row);
        });
        bindShareCardActions(
          srvContacts2,
          (id, projectName, fromName) => {
            if (projectName === "Contacto") {
              acceptShareDirect(id, "");
            } else {
              showAcceptShareModal(id, projectName, fromName);
            }
          },
          (id) => rejectShareDirect(id)
        );
        return;
      }
    }
  }
  if (colEl) {
    pend.forEach((s) => {
      const c = matchShareToContact(s, lastContactsCache);
      const card = document.createElement("div");
      card.className = "dash-card connection-card contact-pending-share";
      card.dataset.shareId = s.id || 0;
      card.innerHTML = pendingShareCardHtml(s, !c);
      colEl.appendChild(card);
    });
    bindShareCardActions(
      colEl,
      (id, projectName, fromName) => {
        if (projectName === "Contacto") {
          acceptShareDirect(id, "");
        } else {
          showAcceptShareModal(id, projectName, fromName);
        }
      },
      (id) => rejectShare(id)
    );
    return;
  }
  const srvContacts3 = document.getElementById("servidor-contacts");
  if (srvContacts3) {
    pend.forEach((s) => {
      const c = matchShareToContact(s, lastContactsCache);
      const row = document.createElement("div");
      row.className = "dash-card connection-card contact-pending-share";
      row.dataset.shareId = s.id || 0;
      row.innerHTML = pendingShareCardHtml(s, !c);
      srvContacts3.appendChild(row);
    });
    bindShareCardActions(
      srvContacts3,
      (id, projectName, fromName) => {
        if (projectName === "Contacto") {
          acceptShareDirect(id, "");
        } else {
          showAcceptShareModal(id, projectName, fromName);
        }
      },
      (id) => rejectShareDirect(id)
    );
  }
}
function renderPendingProjectShares(pending) {
  document.querySelectorAll(".pending-project-share").forEach((el) => el.remove());
  const incoming = partitionPendingShares(pending).incomingProjects;
  if (incoming.length === 0) return;
  const serverMode4 = serverMode;
  const targetId = serverMode4 ? "servidor-projects" : "dash-projects";
  const colEl = document.getElementById(targetId) || document.getElementById(serverMode4 ? "dash-projects" : "servidor-projects");
  if (!colEl) return;
  const heading = document.createElement("div");
  heading.className = "dash-column-group-title pending-project-share";
  heading.textContent = "Invitaciones de proyecto";
  colEl.prepend(heading);
  let anchor = heading;
  incoming.forEach((s) => {
    const card = document.createElement("div");
    card.className = "dash-card connection-card pending-project-share";
    card.dataset.shareId = s.id || 0;
    card.innerHTML = pendingShareCardHtml(s, false);
    anchor.after(card);
    anchor = card;
  });
  bindShareCardActions(
    colEl,
    (id, projectName, fromName) => showAcceptShareModal(id, projectName, fromName),
    (id) => serverMode4 ? rejectShareDirect(id) : rejectShare(id)
  );
}
async function refreshInboxBadge() {
  try {
    const resp = await apiRaw("/api/sync/inbox?count=1");
    if (resp && resp.ok) {
      const data = await resp.json();
      const badge = document.getElementById("inbox-pending-badge");
      if (badge) {
        const n = data && typeof data.count === "number" ? data.count : 0;
        badge.textContent = n > 0 ? "Inbox " + n : "";
        badge.classList.toggle("hidden", n === 0);
      }
    }
  } catch (e) {
  }
}

// web/static/core/join-utils.js
function decodeJoinToken(token) {
  try {
    const parts = token.split(".");
    if (parts.length < 2) return null;
    const payloadB64 = parts[0];
    const padded = payloadB64 + "=".repeat((4 - payloadB64.length % 4) % 4);
    const json = atob(padded.replace(/-/g, "+").replace(/_/g, "/"));
    return JSON.parse(json);
  } catch (e) {
    console.error("Failed to decode token:", e);
    return null;
  }
}
function extractJoinToken(input) {
  const raw = (input || "").trim();
  if (!raw) return "";
  const m = raw.match(/[?&]join_token=([^&]+)/);
  return m ? decodeURIComponent(m[1]) : raw;
}

// web/static/features/server/join-mode-check.js
function decideJoinMode(payload, targetHealth) {
  if (!payload?.server_url) {
    return { allow: true, message: null };
  }
  if (!targetHealth) {
    return { allow: true, message: null };
  }
  if (targetHealth.server_mode !== true) {
    return { allow: true, message: null };
  }
  const projectId = Number(payload?.project_id);
  if (projectId > 0) {
    return { allow: true, level: "info", message: "Destino en modo servidor. Continuando con la uni\xF3n al proyecto..." };
  }
  return { allow: false, level: "warning", message: "Ese destino es un servidor. Usa + Nuevo > Servidor para registrar el servidor en lugar de unirte a un proyecto." };
}

// web/static/features/server/owner-retry.js
var OWNER_RETRY_DELAYS_MS = [5e3, 15e3, 3e4];
function normalizeOwnerURL(value) {
  return String(value || "").trim().replace(/\/+$/, "");
}
async function retryOwnerReachability({ serverUrl, probe, onRecovered, sleepFn }) {
  const base = normalizeOwnerURL(serverUrl);
  if (!base) {
    return { recovered: false, attempts: 0, skipped: true };
  }
  for (let i = 0; i < OWNER_RETRY_DELAYS_MS.length; i++) {
    await sleepFn(OWNER_RETRY_DELAYS_MS[i]);
    const ok = await probe(base);
    if (ok) {
      console.info("[owner-retry] owner reachable again:", base);
      if (onRecovered) {
        try {
          await onRecovered(base);
        } catch (e) {
          console.error("[owner-retry] onRecovered fall\xF3:", e);
        }
      }
      return { recovered: true, attempts: i + 1, skipped: false };
    }
  }
  console.warn("[owner-retry] owner still unreachable after background retries:", base);
  return { recovered: false, attempts: OWNER_RETRY_DELAYS_MS.length, skipped: false };
}

// web/static/features/server/server-share.js
function resolveDeps(deps) {
  return Object.assign({
    api: apiRaw,
    showToast,
    ConfirmationModal,
    escapeHtml,
    hubAdmissionCapabilities,
    hubCapacityReason,
    isProjectLockedState,
    trapFocus,
    releaseFocusTrap,
    restoreFocus,
    closeModal,
    loadContacts,
    loadDashboard,
    getCurrentUser: () => currentUser,
    getLastContactsCache: () => lastContactsCache,
    setLastContactsCache,
    getOpenTabs: () => openTabs,
    getActiveTabId: () => activeTabId,
    getTabStates: () => tabStates,
    tabStates,
    openTabs,
    pollAcceptPullProgress,
    setInterval,
    clearInterval,
    setTimeout
  }, deps);
}
async function updateProjectServerToggle(tabId, projectId, deps) {
  deps = resolveDeps(deps);
  for (const key of ["api", "isProjectLockedState", "getLastContactsCache", "setLastContactsCache"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-share] missing required dep: " + key);
    }
  }
  const btn = document.getElementById(`pd-btn-send-server-${tabId}`);
  const label = document.getElementById(`pd-send-server-label-${tabId}`);
  if (!btn) return;
  const tabStates3 = deps.tabStates || (typeof deps.getTabStates === "function" ? deps.getTabStates() : null);
  let lastContactsCache3 = deps.getLastContactsCache();
  const pid = projectId || tabStates3 && tabStates3[tabId] && tabStates3[tabId].currentProject && tabStates3[tabId].currentProject.id;
  if (!pid) {
    const m = tabId && tabId.match(/^project-(\d+)$/);
    const pid2 = m ? parseInt(m[1], 10) : null;
    if (!pid2) {
      btn.style.display = "none";
      if (label) label.style.display = "none";
      return;
    }
    projectId = pid2;
  }
  const pid3 = projectId || pid;
  btn.classList.remove("u-js-hidden");
  btn.style.display = "";
  if (label) {
    label.classList.remove("u-js-hidden");
    label.style.display = "";
    label.textContent = "Servidor";
  }
  let sent = false;
  try {
    const r = await deps.api("/api/remote-projects");
    if (r.ok) {
      const rps = await r.json().catch(() => []) || [];
      sent = rps.some((rp) => rp.project_id === pid3 && isConfirmedHostedRemoteProject(rp));
    }
  } catch (e) {
  }
  const lockedNow = deps.isProjectLockedState(pid3);
  const blockedSend = lockedNow && !sent;
  btn.classList.toggle("dash-host-server", sent);
  btn.classList.toggle("is-lock-blocked", blockedSend);
  btn.classList.toggle("dash-send-accent", !blockedSend && !sent);
  btn.dataset.locked = blockedSend ? "true" : "false";
  btn.setAttribute("aria-disabled", blockedSend ? "true" : "false");
  const knob = btn.querySelector(".pd-server-switch-knob");
  if (sent) {
    btn.disabled = false;
    btn.style.opacity = "1";
    btn.style.cursor = "pointer";
    btn.setAttribute("aria-checked", "true");
    btn.style.background = "#4caf50";
    if (knob) knob.style.left = "22px";
    btn.title = "Quitar proyecto del servidor";
    if (label) {
      label.textContent = "En servidor";
      label.style.color = "var(--success, #4caf50)";
    }
    btn.onclick = () => revokeFromServer(pid3, {}, deps);
    return;
  }
  if (blockedSend) {
    btn.disabled = true;
    btn.style.background = "";
    btn.classList.remove("dash-send-accent", "dash-host-available", "dash-host-local");
    btn.title = "Proyecto bloqueado: desbloqu\xE9alo para enviarlo al servidor";
    btn.onclick = null;
    if (knob) knob.style.left = "2px";
    if (label) {
      label.textContent = "Bloqueado: desbloquea para enviar";
      label.style.color = "var(--text-secondary)";
    }
    return;
  }
  let hasServer = false;
  let serverContacts = [];
  try {
    if (!lastContactsCache3 || !lastContactsCache3.length) {
      const r = await deps.api("/api/contacts/");
      if (r.ok) {
        lastContactsCache3 = await r.json().catch(() => []) || [];
        deps.setLastContactsCache(lastContactsCache3);
      }
    }
    try {
      const r2 = await deps.api("/api/contacts/");
      if (r2.ok) {
        const c2 = await r2.json().catch(() => []) || [];
        if (c2.length) {
          lastContactsCache3 = c2;
          deps.setLastContactsCache(c2);
        }
      }
    } catch (e) {
    }
    serverContacts = (lastContactsCache3 || []).filter((c) => c.server_url && String(c.server_url).trim() !== "");
    hasServer = serverContacts.length > 0;
  } catch (e) {
  }
  if (!hasServer) {
    btn.classList.remove("u-js-hidden");
    btn.style.display = "";
    if (label) {
      label.classList.remove("u-js-hidden");
      label.style.display = "";
      label.textContent = "Servidor";
    }
    btn.disabled = true;
    btn.style.opacity = "0.4";
    btn.style.cursor = "not-allowed";
    btn.setAttribute("aria-checked", "false");
    btn.style.background = "#9e9e9e";
    const knobNoServer = btn.querySelector(".pd-server-switch-knob");
    if (knobNoServer) knobNoServer.style.left = "2px";
    btn.title = "A\xF1ade primero un servidor en Conexiones";
    btn.onclick = null;
    return;
  }
  btn.disabled = false;
  btn.style.opacity = "1";
  btn.style.cursor = "pointer";
  btn.setAttribute("aria-checked", "false");
  btn.style.background = "";
  if (knob) knob.style.left = "2px";
  btn.title = "Enviar proyecto a un servidor";
  if (label) {
    label.textContent = "Enviar a servidor";
    label.style.color = "var(--text-secondary)";
  }
  btn.onclick = () => sendToServer(pid3, deps);
}
function sendToServerFromProjectTab(deps) {
  deps = resolveDeps(deps);
  for (const key of ["getOpenTabs", "getActiveTabId"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-share] missing required dep: " + key);
    }
  }
  let pid = null;
  try {
    const openTabs4 = deps.getOpenTabs();
    const tab = openTabs4.find((t) => t.id === deps.getActiveTabId() && t.type === "project");
    if (tab) pid = tab.projectId;
  } catch (e) {
  }
  if (pid) sendToServer(pid, deps);
}
async function revokeFromServer(projectId, opts = {}, deps) {
  deps = resolveDeps(deps);
  for (const key of ["api", "showToast", "loadDashboard", "loadContacts", "getOpenTabs"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-share] missing required dep: " + key);
    }
  }
  if (!deps.ConfirmationModal || typeof deps.ConfirmationModal.show !== "function") {
    throw new TypeError("[server-share] missing required dep: ConfirmationModal");
  }
  if (!opts.skipConfirmation) {
    const confirmed = await deps.ConfirmationModal.show("\xBFQuitar este proyecto del servidor? Se eliminar\xE1n los datos del servidor.", {
      title: "Quitar del servidor",
      confirmText: "Quitar",
      variant: "danger"
    });
    if (!confirmed) return;
  }
  let globalProjectId = "";
  try {
    const pr = await deps.api("/api/projects");
    if (pr.ok) {
      const list = await pr.json().catch(() => []);
      const arr = Array.isArray(list) ? list : list && Array.isArray(list.projects) ? list.projects : [];
      const found = arr.find((p) => p && (p.id === projectId || p.project_id === projectId));
      if (found) globalProjectId = found.global_project_id || found.global_id || "";
    }
  } catch (e) {
  }
  let serverUrls = [];
  let revokeLocalOK = false;
  try {
    const r = await deps.api("/api/remote-projects/revoke-local", {
      method: "POST",
      body: JSON.stringify(globalProjectId ? { global_project_id: globalProjectId, project_id: projectId } : { project_id: projectId })
    });
    revokeLocalOK = !!r.ok;
    if (r.ok) {
      const d = await r.json().catch(() => ({}));
      serverUrls = d.server_urls || [];
    }
  } catch (e) {
    console.warn("revoke-local failed", e);
    revokeLocalOK = false;
  }
  let ownerUrl = "";
  try {
    const nr = await deps.api("/api/network/status");
    if (nr.ok) {
      const nj = await nr.json().catch(() => ({}));
      const lanIp = nj.details && nj.details.lan_ip ? nj.details.lan_ip : nj.lan_ip || "";
      const port = window.location.port || "9091";
      if (lanIp) ownerUrl = window.location.protocol + "//" + lanIp + ":" + port;
      else ownerUrl = window.location.origin;
    }
  } catch (e) {
    ownerUrl = window.location.origin;
  }
  if (!ownerUrl) ownerUrl = window.location.origin;
  let serverRevocationOK = true;
  for (const su of serverUrls) {
    try {
      const serverRevoke = await deps.api(su.replace(/\/$/, "") + "/api/remote-projects/revoke", {
        method: "POST",
        body: JSON.stringify(globalProjectId ? { project_id: projectId, owner_url: ownerUrl, global_project_id: globalProjectId } : { project_id: projectId, owner_url: ownerUrl })
      });
      if (!serverRevoke.ok) serverRevocationOK = false;
    } catch (e) {
      console.warn("server revoke notify failed", su, e);
      serverRevocationOK = false;
    }
  }
  let hostedDeleteOK = true;
  try {
    const hostedDelete = await deps.api(`/api/projects?action=delete_hosted_copy&id=${encodeURIComponent(projectId)}`, { method: "DELETE" });
    hostedDeleteOK = !!hostedDelete.ok;
  } catch (e) {
    console.warn("hosted-copy delete command failed", e);
    hostedDeleteOK = false;
  }
  const revocationOK = revokeLocalOK && serverRevocationOK && hostedDeleteOK;
  if (!opts.silent) {
    if (revocationOK) deps.showToast("Proyecto quitado del servidor", "success");
    else deps.showToast("No se pudo quitar el proyecto del servidor", "error");
  }
  try {
    await deps.loadDashboard();
  } catch (e) {
  }
  try {
    await deps.loadContacts();
  } catch (e) {
  }
  try {
    const openTabs4 = deps.getOpenTabs();
    const tab = openTabs4.find((t) => t.type === "project" && t.projectId === projectId);
    if (tab) updateProjectServerToggle(tab.id, projectId, deps);
  } catch (e) {
  }
  return revocationOK;
}
function refreshOpenProjectServerToggles(deps) {
  deps = resolveDeps(deps);
  try {
    const openTabs4 = typeof deps.getOpenTabs === "function" ? deps.getOpenTabs() : deps.openTabs;
    if (!Array.isArray(openTabs4)) return;
    openTabs4.filter((t) => t.type === "project").forEach((t) => {
      updateProjectServerToggle(t.id, t.projectId, deps);
    });
  } catch (e) {
  }
}
function toggleServerShareOptIn(checked) {
  const cta = document.getElementById("server-share-generate");
  if (cta) cta.disabled = !checked;
}
async function generateServerShareLink(deps) {
  deps = resolveDeps(deps);
  for (const key of ["api", "showToast", "getCurrentUser"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-share] missing required dep: " + key);
    }
  }
  const optIn = document.getElementById("server-share-optin");
  if (!optIn || !optIn.checked) return;
  let did = "";
  try {
    const ir = await deps.api("/api/identity");
    if (ir.ok) {
      const ij = await ir.json().catch(() => ({}));
      did = ij.user_id || "";
    }
  } catch (e) {
  }
  if (!did) {
    deps.showToast("No se pudo leer la identidad del servidor", "error");
    return;
  }
  let tailcatAddr = "";
  let serverUrl = window.location.origin;
  try {
    const nr = await deps.api("/api/network/status");
    if (nr.ok) {
      const nj = await nr.json().catch(() => ({}));
      tailcatAddr = nj.details && nj.details.tailcat_addr || nj.tailcat_addr || "";
      const lanIp = nj.lan_ip || nj.details && nj.details.lan_ip || "";
      const port = window.location.port || "9091";
      if (lanIp) {
        serverUrl = window.location.protocol + "//" + lanIp + ":" + port;
      }
    }
  } catch (e) {
  }
  const currentUser3 = deps.getCurrentUser();
  const payload = {
    v: 1,
    role: "Servidor",
    server_url: serverUrl,
    did,
    name: currentUser3 && (currentUser3.display_name || currentUser3.username) || "Servidor",
    tailcat_addr: tailcatAddr
  };
  const linkValue = SERVER_SHARE_PREFIX + encodeBase64Url(JSON.stringify(payload));
  const link = document.getElementById("server-share-link");
  if (link) link.value = linkValue;
  const output = document.getElementById("server-share-output");
  if (output) output.classList.remove("u-js-hidden");
  output.style.display = "";
  const copyBtn = document.getElementById("server-share-copy");
  if (copyBtn) copyBtn.classList.remove("u-js-hidden");
  copyBtn.style.display = "";
  const cta = document.getElementById("server-share-generate");
  if (cta) cta.disabled = true;
}
function copyServerShareLink(deps) {
  deps = resolveDeps(deps);
  for (const key of ["showToast", "closeModal"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-share] missing required dep: " + key);
    }
  }
  const input = document.getElementById("server-share-link");
  if (!input || !input.value) return;
  const doClose = () => {
    setTimeout(() => deps.closeModal("server-share-modal"), 300);
  };
  copyToClipboard(input.value).then(() => {
    deps.showToast("Enlace copiado", "success");
    doClose();
  }).catch(() => {
    input.select();
    deps.showToast("No se pudo copiar el enlace", "error");
  });
}
async function sendToServer(projectId, deps) {
  deps = resolveDeps(deps);
  for (const key of ["api", "showToast", "hubAdmissionCapabilities", "hubCapacityReason", "escapeHtml", "trapFocus"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-share] missing required dep: " + key);
    }
  }
  const contactsResp = await deps.api("/api/contacts/");
  if (!contactsResp.ok) {
    deps.showToast("Error al cargar contactos", "error");
    return;
  }
  const contacts = await contactsResp.json();
  const serverContacts = (contacts || []).filter((c) => c.kind === "server" && c.verified_at && String(c.verified_at).trim() !== "");
  if (serverContacts.length === 0) {
    deps.showToast("No hay conexiones de custodio aceptadas. Acepta la conexi\xF3n antes de alojar un proyecto.", "warning");
    return;
  }
  const capabilities = await deps.hubAdmissionCapabilities(projectId);
  const canHost = capabilities.can_host !== false;
  const reason = deps.hubCapacityReason(capabilities) || CAPACITY_WARNING_TEXT;
  const capacityInfo = {
    capacity_warning: !canHost,
    can_host: canHost,
    message: reason
  };
  const capacityWarningHtml = renderCapacityWarning(capacityInfo, deps.escapeHtml);
  const disabledAttr = canHost ? "" : "disabled";
  const serverOptions = serverContacts.map((c) => serverOptionHtml(c)).join("");
  const modalHtml = `
        <div class="modal" id="send-to-server-modal" role="dialog" aria-modal="true" aria-labelledby="send-to-server-title" style="z-index:200">
            <div class="modal-content">
                <h3 id="send-to-server-title">Enviar proyecto a servidor</h3>
                <p style="color:var(--text-secondary);margin:var(--space-4) 0;">Selecciona el servidor destino:</p>
                ${capacityWarningHtml}
                <div class="form-group">
                    <select id="send-to-server-select" class="w-full" style="margin-bottom:var(--space-3);" ${disabledAttr}>
                        <option value="">-- Seleccionar servidor --</option>
                        ${serverOptions}
                    </select>
                </div>
                <div class="modal-actions">
                    <button class="btn btn-secondary" data-action="server-share-cancel">Cancelar</button>
                    <button class="btn btn-primary" data-action="server-share-confirm" data-project-id="${projectId}" ${disabledAttr} title="${canHost ? "Enviar proyecto" : deps.escapeHtml(reason)}">Enviar</button>
                </div>
            </div>
        </div>
    `;
  const existing = document.getElementById("send-to-server-modal");
  if (existing) existing.remove();
  document.body.insertAdjacentHTML("beforeend", modalHtml);
  const modal = document.getElementById("send-to-server-modal");
  const sendTrigger = document.activeElement;
  if (sendTrigger && sendTrigger.id && modal) {
    const mc = modal.querySelector(".modal-content");
    if (mc) mc.dataset.triggerId = sendTrigger.id;
  }
  requestAnimationFrame(() => modal.classList.add("active"));
  deps.trapFocus(modal);
}
function closeSendToServerModal(deps) {
  deps = resolveDeps(deps);
  for (const key of ["releaseFocusTrap", "restoreFocus"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-share] missing required dep: " + key);
    }
  }
  const modal = document.getElementById("send-to-server-modal");
  if (modal) {
    deps.releaseFocusTrap(modal);
    modal.classList.remove("active");
    const content = modal.querySelector(".modal-content");
    const triggerId = content && content.dataset && content.dataset.triggerId;
    if (triggerId) {
      const trigger = document.getElementById(triggerId);
      if (trigger) trigger.focus();
    } else {
      deps.restoreFocus();
    }
    setTimeout(() => modal.remove(), 150);
  }
}
async function confirmSendToServer(projectId, deps) {
  deps = resolveDeps(deps);
  for (const key of ["api", "showToast", "hubAdmissionCapabilities", "hubCapacityReason"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-share] missing required dep: " + key);
    }
  }
  if (!deps.ConfirmationModal || typeof deps.ConfirmationModal.show !== "function") {
    throw new TypeError("[server-share] missing required dep: ConfirmationModal");
  }
  const select = document.getElementById("send-to-server-select");
  const serverContactId = select ? select.value : "";
  if (!serverContactId) {
    deps.showToast("Selecciona un servidor", "warning");
    return;
  }
  closeSendToServerModal(deps);
  const contactsResp = await deps.api("/api/contacts/");
  if (!contactsResp.ok) {
    deps.showToast("Error al cargar contactos", "error");
    return;
  }
  const contacts = await contactsResp.json();
  const server = contacts.find((c) => String(c.id) === serverContactId);
  if (!server || server.kind !== "server" || !server.verified_at || String(server.verified_at).trim() === "") {
    deps.showToast("Solo se puede alojar en una conexi\xF3n de custodio aceptada.", "warning");
    return;
  }
  if (!await deps.ConfirmationModal.show(`Enviar proyecto a "${server.display_name}"?`, {
    title: "Confirmar env\xEDo a servidor",
    confirmText: "Enviar",
    variant: "primary"
  })) return;
  try {
    deps.showToast("Enviando proyecto al servidor...", "info");
    const resp = await deps.api("/api/network/share", {
      method: "POST",
      body: JSON.stringify({
        peer_server_url: server.server_url || "",
        peer_tailcat_addr: server.tailcat_addr || "",
        project_id: projectId,
        folder_path: "/",
        access: "rw"
      })
    });
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      const hubReason = deps.hubCapacityReason(err);
      deps.showToast(hubReason || "Error al enviar: " + (err.error || resp.status), "error");
      return;
    }
    const capacities = await deps.hubAdmissionCapabilities(projectId);
    if (capacities.can_host === false) {
      deps.showToast(deps.hubCapacityReason(capacities) || CAPACITY_WARNING_TEXT, "warning");
    } else {
      deps.showToast("Proyecto enviado; la autoridad decidir\xE1 si se aloja", "success");
    }
    pollForServerAcceptAndSync(projectId, serverContactId, deps);
  } catch (e) {
    deps.showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
async function pollForServerAcceptAndSync(projectId, serverContactId, deps) {
  deps = resolveDeps(deps);
  for (const key of ["api", "loadContacts"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-share] missing required dep: " + key);
    }
  }
  const setIntervalImpl = typeof deps.setInterval === "function" ? deps.setInterval : setInterval;
  const clearIntervalImpl = typeof deps.clearInterval === "function" ? deps.clearInterval : clearInterval;
  const setTimeoutImpl = typeof deps.setTimeout === "function" ? deps.setTimeout : setTimeout;
  try {
    const contactsResp = await deps.api("/api/contacts/");
    if (contactsResp.ok) {
      const contacts = await contactsResp.json().catch(() => []);
      const serverContact = (contacts || []).find((c) => String(c.id) === String(serverContactId));
      if (serverContact && serverContact.server_url) {
        await deps.api("/api/remote-projects/own-register", {
          method: "POST",
          body: JSON.stringify({
            project_id: projectId,
            server_url: serverContact.server_url,
            server_name: serverContact.display_name || ""
          })
        }).catch(() => {
        });
        try {
          await deps.loadContacts();
        } catch (e) {
        }
        try {
          refreshOpenProjectServerToggles(deps);
        } catch (e) {
        }
      }
    }
  } catch (e) {
  }
  const checkInterval = setIntervalImpl(async () => {
    try {
      const resp = await deps.api("/api/remote-projects");
      if (!resp.ok) return;
      const rows = await resp.json().catch(() => []);
      const serverResp = await deps.api("/api/contacts/");
      const server = serverResp.ok ? await serverResp.json().catch(() => []) : [];
      const serverContact = (server || []).find((c) => String(c.id) === String(serverContactId));
      if (!serverContact) return;
      const rp = (rows || []).find(
        (r) => r.server_url === serverContact.server_url && r.project_id === projectId && isConfirmedHostedRemoteProject(r)
      );
      if (rp) {
        clearIntervalImpl(checkInterval);
        try {
          await deps.loadContacts();
        } catch (e) {
        }
        try {
          refreshOpenProjectServerToggles(deps);
        } catch (e) {
        }
        try {
          const openTabs4 = typeof deps.getOpenTabs === "function" ? deps.getOpenTabs() : Array.isArray(deps.openTabs) ? deps.openTabs : null;
          const tab = openTabs4 ? openTabs4.find((t) => t.type === "project" && t.projectId === projectId) : null;
          if (tab) {
            updateProjectServerToggle(tab.id, projectId, deps);
          }
        } catch (e) {
        }
        if (typeof deps.pollAcceptPullProgress === "function") {
          deps.pollAcceptPullProgress(rp.id, serverContact.display_name || "Proyecto", "push");
        }
      }
    } catch (e) {
      console.warn("pollForServerAcceptAndSync error:", e);
    }
  }, 2e3);
  setTimeoutImpl(() => clearIntervalImpl(checkInterval), 2 * 60 * 1e3);
}

// web/static/ui/prompt-modal.js
var FileBrowserModal = {
  _resolve: null,
  _overlay: null,
  _triggerId: null,
  _currentPath: "",
  show(initialPath = "") {
    return new Promise((resolve) => {
      this._resolve = resolve;
      this.hide();
      const active = document.activeElement;
      if (active && active.id) this._triggerId = active.id;
      else this._triggerId = null;
      this._overlay = document.createElement("div");
      this._overlay.className = "modal active";
      this._overlay.style.zIndex = "250";
      this._overlay.setAttribute("role", "dialog");
      this._overlay.setAttribute("aria-modal", "true");
      this._overlay.setAttribute("aria-labelledby", "browse-title");
      this._overlay.innerHTML = `
                <div class="modal-content" style="max-width:500px;max-height:70vh;display:flex;flex-direction:column;">
                    <h3 id="browse-title">Seleccionar carpeta</h3>
                    <div class="browse-breadcrumb" id="browse-breadcrumb" style="font-size:var(--fs-sm);color:var(--text-secondary);margin:var(--space-2) 0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;"></div>
                    <div id="browse-list" style="flex:1;overflow-y:auto;min-height:200px;max-height:400px;border:1px solid var(--border);border-radius:var(--radius);padding:var(--space-1);"></div>
                    <div class="modal-actions" style="margin-top:var(--space-3);">
                        <button class="btn btn-secondary" data-action="cancel">Cancelar</button>
                        <button class="btn btn-primary" data-action="select" disabled>Seleccionar</button>
                    </div>
                </div>
            `;
      this._overlay.appendChild(this._overlay.querySelector(".modal-content"));
      const cancelBtn = this._overlay.querySelector('[data-action="cancel"]');
      const selectBtn = this._overlay.querySelector('[data-action="select"]');
      cancelBtn.addEventListener("click", () => this.hide(null));
      selectBtn.addEventListener("click", () => this.hide(this._currentPath));
      this._overlay.addEventListener("click", (e) => {
        if (e.target === this._overlay) this.hide(null);
      });
      document.body.appendChild(this._overlay);
      trapFocus(this._overlay);
      this._loadBrowse(initialPath || "");
    });
  },
  async _loadBrowse(path) {
    const list = this._overlay.querySelector("#browse-list");
    const breadcrumb = this._overlay.querySelector("#browse-breadcrumb");
    const selectBtn = this._overlay.querySelector('[data-action="select"]');
    list.innerHTML = '<p style="color:var(--text-secondary);padding:var(--space-2);">Cargando...</p>';
    try {
      const url = path ? `/api/browse?path=${encodeURIComponent(path)}` : "/api/browse";
      const resp = await apiRaw(url);
      if (!resp.ok) throw new Error("browse failed");
      const data = await resp.json();
      this._currentPath = data.path;
      breadcrumb.textContent = data.path;
      let html = "";
      if (data.parent) {
        html += `<div class="browse-item" data-path="${escapeHtml(data.parent)}" style="padding:var(--space-2);cursor:pointer;border-radius:var(--radius);display:flex;align-items:center;gap:var(--space-2);">
                    <span style="opacity:0.5;">\u{1F4C2}</span><span>...</span>
                </div>`;
      }
      for (const dir of data.directories || []) {
        html += `<div class="browse-item" data-path="${escapeHtml(dir.path)}" style="padding:var(--space-2);cursor:pointer;border-radius:var(--radius);display:flex;align-items:center;gap:var(--space-2);">
                    <span style="opacity:0.5;">\u{1F4C1}</span><span>${escapeHtml(dir.name)}</span>
                </div>`;
      }
      if (!data.directories || data.directories.length === 0) {
        html = renderEmptyState({ message: "Sin subcarpetas", hint: "Puedes seleccionar esta carpeta aunque no tenga subcarpetas." });
      }
      list.innerHTML = html;
      selectBtn.disabled = false;
      list.querySelectorAll(".browse-item").forEach((item) => {
        item.addEventListener("click", () => {
          this._loadBrowse(item.dataset.path);
        });
        item.addEventListener("dblclick", () => {
          this._currentPath = item.dataset.path;
          this.hide(item.dataset.path);
        });
        item.addEventListener("mouseenter", () => item.style.background = "var(--surface)");
        item.addEventListener("mouseleave", () => item.style.background = "");
      });
    } catch (e) {
      list.innerHTML = renderEmptyState({ message: "Error al cargar la carpeta", hint: e.message || "Error inesperado.", action: { variant: "outline", text: "Reintentar" } });
      const retryBtn = list.querySelector(".empty-state-action button");
      if (retryBtn) retryBtn.onclick = () => this._loadBrowse(path);
    }
  },
  hide(result2) {
    if (this._overlay) {
      releaseFocusTrap(this._overlay);
      this._overlay.classList.remove("active");
      const overlay = this._overlay;
      setTimeout(() => overlay.remove(), 150);
      this._overlay = null;
    }
    if (this._triggerId) {
      const trigger = document.getElementById(this._triggerId);
      if (trigger) trigger.focus();
      this._triggerId = null;
    }
    if (this._resolve) {
      this._resolve(result2 !== void 0 ? result2 : null);
      this._resolve = null;
    }
  }
};

// web/static/features/server/server-actions.js
function actionEl2(ev) {
  const t = ev && ev.target;
  return t && t.closest ? t.closest("[data-action]") : null;
}
function initServerActions() {
  delegateActions(/* @__PURE__ */ new Map([
    ["act_8", () => {
      closeDropdown("new-project-dropdown");
      showJoinProjectModal();
    }],
    ["act_9", () => {
      closeDropdown("new-project-dropdown");
      showAddServerModal();
    }],
    ["act_16", () => loadServerDashboard()],
    ["act_18", () => pickDataFolder()],
    ["act_19", () => saveDataFolder()],
    ["act_20", () => showServerShareModal()],
    ["act_50", (ev) => {
      const el = actionEl2(ev);
      setServerMode2(el ? el.checked : false);
    }],
    ["act_63", () => confirmShare()],
    ["act_81", () => joinProjectWithToken()],
    ["act_85", () => addServerFromLink()],
    ["act_86", (ev) => {
      const el = actionEl2(ev);
      toggleServerShareOptIn(el ? el.checked : false);
    }],
    ["act_88", () => generateServerShareLink()],
    ["act_89", () => copyServerShareLink()],
    ["server-share-cancel", () => closeSendToServerModal()],
    ["server-share-confirm", (ev) => {
      const el = actionEl2(ev);
      confirmSendToServer(parseInt(el && el.dataset ? el.dataset.projectId : "0", 10));
    }],
    ["projects-share-peer", (ev) => {
      const el = actionEl2(ev);
      if (el) showShareModal(el.dataset.peerIp || "", parseInt(el.dataset.peerPort || "0", 10) || 0, el.dataset.peerHost || "");
    }]
  ]));
  document.addEventListener("espejo:load-server-dashboard", () => {
    loadServerDashboard();
  });
  document.addEventListener("espejo:render-connection-blocks", (ev) => {
    renderConnectionBlocks(ev && ev.detail ? ev.detail.remoteProjects : []);
  });
  document.addEventListener("espejo:revoke-from-server", async (ev) => {
    const projectId = ev && ev.detail ? ev.detail.projectId : void 0;
    if (!projectId) return;
    await revokeFromServer(projectId);
    try {
      await loadDashboard();
    } catch (_) {
    }
  });
  document.addEventListener("espejo:refresh-server-toggles", () => {
    try {
      refreshOpenProjectServerToggles();
    } catch (e) {
    }
  });
}
var AUTHORITY_NO_SIGNAL_TEXT = "autoridad sin se\xF1al \u2014 cambios en parking";
async function pickDataFolder() {
  try {
    const resp = await apiRaw("/api/server/pick-folder");
    if (resp && resp.ok) {
      const d = await resp.json();
      if (d && d.path) {
        const input = document.getElementById("data-folder-path");
        if (input) {
          input.value = d.path;
          input.title = d.path;
        }
        loadServerDataFolder();
        return;
      }
    }
    if (resp && resp.status === 204) {
      return;
    }
  } catch (e) {
    console.warn("[pickDataFolder] native picker unavailable, fallback", e);
  }
  try {
    const selected = await FileBrowserModal.show("/");
    if (selected) {
      const input = document.getElementById("data-folder-path");
      if (input) {
        input.value = selected;
        input.title = selected;
      }
      loadServerDataFolder();
    }
  } catch (e) {
    console.error("[pickDataFolder] fallback failed", e);
  }
}
async function saveDataFolder() {
  const input = document.getElementById("data-folder-path");
  const newPath = input ? input.value.trim() : "";
  if (!newPath) {
    showToast("Indica una carpeta de datos", "warning");
    return;
  }
  let confirmOverwrite = false;
  const doMove = async (overwrite) => {
    const btn = null;
    const resp = await apiRaw("/api/server/data-folder/move", {
      method: "POST",
      body: JSON.stringify({ new_path: newPath, confirm_overwrite: overwrite })
    });
    return resp;
  };
  try {
    let resp = await doMove(false);
    if (resp && resp.status === 409) {
      const ok = await ConfirmationModal.show("Se mover\xE1n los datos a la nueva carpeta. La carpeta destino debe estar vac\xEDa o confirmar sobrescritura.", {
        title: "Mover datos",
        confirmText: "Mover datos",
        variant: "danger"
      });
      if (!ok) return;
      confirmOverwrite = true;
      resp = await doMove(true);
    }
    if (resp && resp.ok) {
      const d = await resp.json().catch(() => ({}));
      showToast("Reinicia la app para aplicar", "success");
      setTimeout(() => {
        try {
          location.reload();
        } catch (e) {
        }
      }, 1500);
    } else {
      let msg = "No se pudo guardar la carpeta de datos. Comprueba la ruta y vuelve a intentarlo.";
      try {
        const d = await resp.json();
        if (d && d.error) msg = d.error;
      } catch (e) {
      }
      setFieldErrorState("data-folder-path", "data-folder-error", msg);
      showToast(msg, "error");
    }
  } catch (e) {
    console.error("[saveDataFolder]", e);
    showToast("No se pudo guardar la carpeta de datos. Comprueba la ruta y vuelve a intentarlo.", "error");
  }
}
function showJoinProjectModal() {
  const modal = document.getElementById("join-project-modal");
  const trigger = document.activeElement;
  if (trigger && trigger.id) modal.querySelector(".modal-content").dataset.triggerId = trigger.id;
  modal.classList.add("active");
  trapFocus(modal);
  document.getElementById("join-token").value = "";
  document.getElementById("join-local").value = "";
  setJoinSubmitting(false);
  if (typeof setupServerPathPicker === "function") {
    setupServerPathPicker("join-local", "join-local-list", "join-local-mark");
    markBrowsePath("join-local-mark", null, false);
  }
  document.getElementById("join-token").focus();
}
function setJoinSubmitting(active) {
  const button = document.getElementById("join-submit");
  if (!button) return;
  button.disabled = !!active;
  button.setAttribute("aria-busy", active ? "true" : "false");
  button.textContent = active ? "Uni\xE9ndose" : "Unirse";
}
async function joinProjectWithToken() {
  setJoinSubmitting(true);
  try {
    return await performJoinProjectWithToken();
  } finally {
    setJoinSubmitting(false);
  }
}
async function performJoinProjectWithToken() {
  const token = extractJoinToken(document.getElementById("join-token").value);
  if (!token) {
    showToast("Introduce el token de invitaci\xF3n", "warning");
    return;
  }
  const payload = decodeJoinToken(token);
  const baseUrl = payload?.server_url || window.location.origin;
  const localPath = document.getElementById("join-local").value.trim();
  if (payload?.server_url && /localhost|127\.0\.0\.1/.test(payload.server_url)) {
    showToast("El token apunta a una URL local (localhost). El token se gener\xF3 antes de configurar el acceso y no funcionar\xE1. Pide al propietario que genere un token nuevo con el t\xFAnel activo.", "warning");
  }
  if (payload?.server_url && baseUrl !== window.location.origin) {
    const targetHealth = await probeServerHealth(baseUrl);
    const decision = decideJoinMode(payload, targetHealth);
    if (decision.message) {
      showToast(decision.message, decision.level || "warning");
    }
    if (!decision.allow) {
      return;
    }
  }
  const proxyJoin = !!payload?.server_url && baseUrl !== window.location.origin;
  if (proxyJoin) {
    if (!localPath) {
      showToast("Debes indicar una carpeta local donde guardar la copia del proyecto.", "warning");
      return;
    }
    try {
      const resp = await apiRaw("/api/remote-projects/preview-join", {
        method: "POST",
        body: JSON.stringify({ token, tc_addr: payload.tc_addr || "", tc_port: payload.tc_port || 0, server_url: payload.server_url || baseUrl })
      });
      if (!resp.ok) {
        const body = await resp.json().catch(() => ({}));
        showToast("No se pudo unir al proyecto: " + (body.error || resp.status), "error");
        return;
      }
      const data = await resp.json();
      closeModal("join-project-modal");
      const pwInfo = data.password ? " (usuario: " + data.username + ", password: " + data.password + ")" : "";
      showToast("Proyecto a\xF1adido a tu espacio de trabajo" + pwInfo + (payload.tc_addr ? " (v\xEDa Tailcat)" : ""), "success");
      const saveResp = await apiRaw("/api/remote-projects", {
        method: "POST",
        body: JSON.stringify({
          // 23.18-15 (G-23.18-1): preview-join already resolved the
          // coherent custodian triple. Prefer it over any token value
          // so the owner's identity is never stored as the remote
          // address; the signed custodian_* claims are the fallback.
          server_url: data.server_url || payload.custodian_url || payload.server_url || baseUrl,
          project_id: data.project_id,
          // 22.6-B3: fall back to the invite's own name before posting a blank — a
          // remote project stored without a name is the "card with only
          // an IP" the user reported.
          project_name: data.project_name || payload.project_name || "",
          folder_path: data.folder_path,
          access: data.access || payload.access || "rw",
          username: data.username || "",
          password: data.password || "",
          local_path: localPath,
          tailcat_addr: data.tc_addr || payload.custodian_tc_addr || payload.tc_addr || "",
          token,
          tailcat_port: data.tc_port || payload.custodian_tc_port || payload.tc_port || 0
        })
      }).catch(() => null);
      if (saveResp && saveResp.ok) {
        const saved = await saveResp.json().catch(() => ({}));
        showToast("Sincronizando proyecto en segundo plano...", "info");
        trackBackgroundSync2(saved.remote_project_id || saved.id).catch(() => {
        });
      } else if (saveResp) {
        const saveBody = await saveResp.json().catch(() => ({}));
        showToast("No se pudo registrar el proyecto remoto: " + (saveBody.error || saveResp.status), "error");
      } else {
        showToast("No se pudo registrar el proyecto remoto: sin conexi\xF3n al servidor", "error");
      }
      await loadDashboard();
    } catch (e) {
      showToast("Error de conexi\xF3n: " + e.message, "error");
    }
    return;
  }
  try {
    const response = await fetch(baseUrl + "/api/project/join?token=" + encodeURIComponent(token), {
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" }
    });
    if (!response.ok) {
      const body = await response.json().catch(() => ({}));
      showToast("Token inv\xE1lido: " + (body.error || response.status), "error");
      return;
    }
    const invite = await response.json();
    const displayName = document.getElementById("join-display-name")?.value?.trim() || currentUser && currentUser.display_name || "";
    let joinerDid = "";
    try {
      const ir = await apiRaw("/api/identity");
      if (ir.ok) {
        const ij = await ir.json().catch(() => ({}));
        joinerDid = ij.user_id || ij.did || "";
      }
    } catch (e) {
    }
    const acceptResp = await fetch(baseUrl + "/api/project/join/accept", {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ token, display_name: displayName, joiner_did: joinerDid, tailcat_addr: payload.tc_addr || "" })
    });
    if (acceptResp.ok) {
      const data = await acceptResp.json();
      const crossInstance = baseUrl !== window.location.origin;
      const warnings = Array.isArray(data.warnings) ? data.warnings : [];
      for (const w of warnings) {
        if (String(w).indexOf("propietario") !== -1) {
          showToast(AUTHORITY_NO_SIGNAL_TEXT, "warning");
          startOwnerReachabilityRetry(payload.server_url || baseUrl);
        } else {
          console.warn("[join] warning:", w);
        }
      }
      if (typeof loadContacts === "function") await loadContacts().catch(() => {
      });
      await loadDashboard();
      if (crossInstance && !localPath) {
        showToast("Debes indicar una carpeta local donde guardar la copia del proyecto.", "warning");
        return;
      }
      closeModal("join-project-modal");
      const pwInfo = data.password ? " (usuario: " + data.username + ", password: " + data.password + ")" : "";
      showToast("Proyecto a\xF1adido a tu espacio de trabajo" + pwInfo, "success");
      if (crossInstance) {
        const saveResp = await apiRaw("/api/remote-projects", {
          method: "POST",
          body: JSON.stringify({
            // 23.18-15: same custodian-first resolution as the
            // proxy branch, so both paths persist one identity.
            server_url: data.server_url || data.custodian_url || payload.custodian_url || payload.server_url || baseUrl,
            project_id: data.project_id || invite.project_id,
            project_name: data.project_name || invite.project_name,
            folder_path: data.folder_path || invite.folder_path,
            access: data.access || invite.access,
            username: data.username || "",
            password: data.password || "",
            local_path: localPath,
            tailcat_addr: data.tc_addr || payload.custodian_tc_addr || payload.tc_addr || "",
            tailcat_port: data.tc_port || payload.custodian_tc_port || payload.tc_port || 0
          })
        }).catch(() => null);
        if (saveResp && saveResp.ok) {
          const saved = await saveResp.json().catch(() => ({}));
          showToast("Sincronizando proyecto en segundo plano...", "info");
          trackBackgroundSync2(saved.remote_project_id || saved.id).catch(() => {
          });
        } else if (saveResp) {
          const saveBody = await saveResp.json().catch(() => ({}));
          showToast("No se pudo registrar el proyecto remoto: " + (saveBody.error || saveResp.status), "error");
        } else {
          showToast("No se pudo registrar el proyecto remoto: sin conexi\xF3n al servidor", "error");
        }
      }
      await loadDashboard();
    } else {
      const body = await acceptResp.json().catch(() => ({}));
      showToast("Error al unirse: " + (body.error || acceptResp.status), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}
async function startOwnerReachabilityRetry(serverUrl) {
  const result2 = await retryOwnerReachability({
    serverUrl,
    probe: probeServerHealth,
    sleepFn: sleep,
    onRecovered: async () => {
      try {
        await loadContacts();
      } catch (e) {
      }
      try {
        await loadDashboard();
      } catch (e) {
      }
    }
  });
  if (result2.recovered === false && !result2.skipped) {
    console.warn(AUTHORITY_NO_SIGNAL_TEXT, serverUrl);
  }
}
async function dejarDeAlojar(remoteIdOrGid) {
  const confirmed = await ConfirmationModal.show("\xBFDejar de alojar este proyecto? Se revocar\xE1 el acceso y se borrar\xE1 la copia local del servidor.", {
    title: "Dejar de alojar",
    confirmText: "Dejar de alojar",
    variant: "danger"
  });
  if (!confirmed) return;
  const gid = typeof remoteIdOrGid === "string" && remoteIdOrGid.trim() && Number.isNaN(Number(remoteIdOrGid)) ? remoteIdOrGid.trim() : "";
  const payload = gid ? { global_project_id: gid } : { project_id: remoteIdOrGid };
  try {
    const resp = await apiRaw("/api/remote-projects/revoke-local", {
      method: "POST",
      body: JSON.stringify(payload)
    });
    if (resp.ok) {
      const data = await resp.json().catch(() => ({}));
      if (data.revoked > 0 || data.already_revoked === true) {
        showToast(data.message || "Proyecto dejado de alojar", "success");
      } else {
        showToast("No se dej\xF3 de alojar ning\xFAn proyecto", "error");
      }
      await loadServerDashboard();
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast("Error al dejar de alojar: " + (err.error || resp.status), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
async function forzarSync(remoteId) {
  showToast("Sincronizando\u2026", "info");
  try {
    const resp = await apiRaw(`/api/remote-projects/pull?id=${remoteId}&force=1`, { method: "POST" });
    if (resp.ok) {
      const data = await resp.json().catch(() => ({}));
      const msg = data.message || "Sincronizaci\xF3n iniciada";
      const nothingToDo = data.count === 0 || msg.includes("todav\xEDa no tiene archivos");
      showToast(msg, nothingToDo ? "info" : "success");
      try {
        await loadServerDashboard();
      } catch (e) {
      }
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast("Error al sincronizar: " + (err.error || resp.status), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
async function showCollaboratorLogs(userId) {
  const userName = (typeof lastContactsCache !== "undefined" && lastContactsCache || []).find((c) => c.remote_user_id == userId)?.display_name || String(userId);
  try {
    const resp = await apiRaw(`/api/activity?user_id=${userId}&limit=50`);
    if (!resp.ok) {
      showToast("No se pudo cargar la actividad", "error");
      return;
    }
    const data = await resp.json();
    const activities = data.activities || [];
    const rows = activities.map((a) => {
      const ts = a.created_at ? new Date(a.created_at).toLocaleString("es-ES") : "\u2014";
      const action = escapeHtml(a.action || "");
      const path = escapeHtml(a.path || "");
      const details = escapeHtml(a.details || "");
      return `<tr><td style="padding:4px 8px;border-bottom:1px solid var(--border);">${ts}</td><td style="padding:4px 8px;border-bottom:1px solid var(--border);">${action}</td><td style="padding:4px 8px;border-bottom:1px solid var(--border);">${path}</td><td style="padding:4px 8px;border-bottom:1px solid var(--border);font-size:var(--fs-xs);color:var(--text-secondary);">${details}</td></tr>`;
    }).join("");
    const content = `
            <div style="padding:var(--space-2);">
                <div style="margin-bottom:var(--space-1);font-weight:600;">Actividad de <span style="font-weight:normal;">${escapeHtml(userName)}</span></div>
                <table style="width:100%;border-collapse:collapse;font-size:var(--fs-sm);">
                    <thead>
                        <tr style="text-align:left;color:var(--text-secondary);border-bottom:1px solid var(--border);">
                            <th style="padding:4px 8px;">Fecha</th>
                            <th style="padding:4px 8px;">Acci\xF3n</th>
                            <th style="padding:4px 8px;">Proyecto</th>
                            <th style="padding:4px 8px;">Detalles</th>
                        </tr>
                    </thead>
                    <tbody>${rows || '<tr><td colspan="4" style="padding:8px;color:var(--text-secondary);">Sin actividad registrada</td></tr>'}</tbody>
                </table>
            </div>`;
    openModal({
      title: "Logs \u2014 " + escapeHtml(userName),
      content,
      size: "lg"
    });
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
async function refreshShareFolderSuggestions() {
  const select = document.getElementById("share-project");
  const list = document.getElementById("share-folder-list");
  if (!select || !list) return;
  const projectId = parseInt(select.value, 10);
  if (!projectId) {
    list.innerHTML = "";
    return;
  }
  try {
    const resp = await apiRaw(`/api/files?action=list&project_id=${projectId}&path=${encodeURIComponent("/")}`);
    if (!resp.ok) return;
    const files = await resp.json().catch(() => []);
    list.innerHTML = '<option value="/">' + (files || []).filter((f) => f && f.is_dir).map((d) => `<option value="${escapeHtml(d.path)}">`).join("");
  } catch (e) {
  }
}
async function showShareModal(ip, port, hostname) {
  let owned;
  try {
    const resp = await apiRaw("/api/projects");
    owned = (await resp.json() || []).filter((p) => isOwnedByMe(p));
  } catch (e) {
    owned = [];
  }
  if (owned.length === 0) {
    showToast("Primero crea un proyecto para poder compartirlo.", "warning");
    return;
  }
  const select = document.getElementById("share-project");
  select.innerHTML = owned.map((p) => `<option value="${p.id}">${escapeHtml(p.name)}</option>`).join("");
  select.onchange = refreshShareFolderSuggestions;
  document.getElementById("share-modal-title").textContent = "Compartir proyecto";
  document.getElementById("share-modal-peer").textContent = `Enviar invitaci\xF3n a: ${hostname} (${ip}:${port})`;
  document.getElementById("share-folder").value = "/";
  refreshShareFolderSuggestions();
  const shareModal = document.getElementById("share-modal");
  const shareTrigger = document.activeElement;
  if (shareTrigger && shareTrigger.id && shareModal) {
    const sc = shareModal.querySelector(".modal-content");
    if (sc) sc.dataset.triggerId = shareTrigger.id;
  }
  shareModal.dataset.peerIp = ip;
  shareModal.dataset.peerPort = port;
  shareModal.classList.add("active");
  trapFocus(shareModal);
}
async function confirmShare() {
  const modal = document.getElementById("share-modal");
  const ip = modal.dataset.peerIp;
  const port = parseInt(modal.dataset.peerPort);
  const projectId = parseInt(document.getElementById("share-project").value);
  const folder = document.getElementById("share-folder").value.trim() || "/";
  const access = "rw";
  if (!ip || !port) {
    showToast("Error: datos del peer no disponibles", "error");
    return;
  }
  if (!projectId) {
    showToast("Selecciona un proyecto", "warning");
    return;
  }
  if (!folder.startsWith("/") || /(^|\/)\.\.(\/|$)/.test(folder)) {
    showToast("Carpeta inv\xE1lida: usa una ruta dentro del proyecto como / o /footage", "warning");
    return;
  }
  try {
    const response = await apiRaw("/api/network/share-request", {
      method: "POST",
      body: JSON.stringify({ peer_ip: ip, peer_port: port, project_id: projectId, folder_path: folder, access })
    });
    if (response.ok) {
      const data = await response.json();
      closeModal("share-modal");
      if (data && data.server_url && data.token) {
        renderInviteLinkModal(data);
      } else {
        showToast(data.message || "Invitaci\xF3n enviada correctamente", "success");
      }
      loadDashboard();
    } else {
      const err = await response.json().catch(() => ({}));
      showToast("Error al compartir: " + (err.error || response.status) + (err.detail ? " \u2014 " + err.detail : ""), "error");
      if (err && err.server_url && err.token) renderInviteLinkModal(err);
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}

// web/static/features/server/server-dashboard.js
function resolveDeps2(deps) {
  return Object.assign({
    getServerMode: () => serverMode,
    getServerModeKnown: () => serverModeKnown,
    getOutgoingContactInvites: () => outgoingContactInvites,
    getLastContactsCache: () => lastContactsCache,
    getPendingSharesState: () => pendingSharesStore.state,
    getTransferState: () => transferStore.state,
    loadServerDashboard,
    api: apiRaw,
    escapeHtml,
    shortContactURL,
    shortContactDID,
    formatBytes,
    PRESENCE_WINDOW_MS,
    displayContactName,
    contactStateLabel,
    contactTypeLabel,
    contactDetailStateLabel,
    isAcceptedContact,
    buildCollaboratorModel,
    renderSharedProjects,
    hasActiveInlineEdit,
    captureDashboardDetails,
    restoreDashboardDetails,
    renderConnectionPresence,
    dejarDeAlojar,
    forzarSync,
    inviteContact,
    showCollaboratorLogs,
    deleteContactMutual,
    loadPendingInboxPanel,
    startInboxPolling,
    renderPendingSharesInConexiones,
    renderPendingProjectShares,
    hubCapacityReason,
    renderCapacityWarning,
    setFieldErrorState
  }, deps);
}
function updateServerModeUI(deps) {
  deps = resolveDeps2(deps);
  const serverMode4 = deps.getServerMode ? deps.getServerMode() : false;
  const badge = document.getElementById("server-mode-badge");
  const dashboardServer = document.getElementById("dashboard-server-mode");
  const configPlaceholder = document.getElementById("server-config-placeholder");
  const dashboardNormal = document.querySelector('[data-tab-content="dashboard"] .dash-columns');
  const revertSection = document.getElementById("server-revert-section");
  const toggle = document.getElementById("server-mode-toggle");
  const mgmt = document.getElementById("dashboard-server-mgmt");
  if (serverMode4) {
    if (badge) badge.classList.remove("hidden");
    if (dashboardServer) dashboardServer.classList.remove("hidden");
    if (configPlaceholder) configPlaceholder.classList.remove("hidden");
    if (dashboardNormal) dashboardNormal.classList.add("hidden");
    if (revertSection) revertSection.classList.remove("hidden");
    if (toggle) toggle.checked = true;
    const mgmtLoaded = mgmt && !mgmt.classList.contains("hidden");
    if (!mgmtLoaded && deps.loadServerDashboard) deps.loadServerDashboard();
  } else {
    if (badge) badge.classList.add("hidden");
    if (dashboardServer) dashboardServer.classList.add("hidden");
    if (configPlaceholder) configPlaceholder.classList.add("hidden");
    if (dashboardNormal) dashboardNormal.classList.remove("hidden");
    if (revertSection) revertSection.classList.add("hidden");
    if (toggle) toggle.checked = false;
    if (mgmt) mgmt.classList.add("hidden");
  }
  toggleClientSurfaces(deps);
}
function toggleClientSurfaces(deps) {
  deps = resolveDeps2(deps);
  const serverMode4 = deps.getServerMode ? deps.getServerMode() : false;
  const surfaces = document.querySelectorAll("[data-client-surface]");
  surfaces.forEach((el) => {
    if (serverMode4) {
      el.classList.add("hidden");
      el.setAttribute("aria-hidden", "true");
    } else {
      el.classList.remove("hidden");
      el.removeAttribute("aria-hidden");
    }
  });
}
function renderServerDashboardState(state, errorMessage) {
  const loading = document.getElementById("servidor-loading");
  const errorBox = document.getElementById("servidor-error");
  const errorText2 = document.getElementById("servidor-error-text");
  const uptime = document.getElementById("servidor-uptime");
  const integrity = document.getElementById("servidor-integrity");
  const placeholder = document.getElementById("servidor-placeholder");
  const actions = document.getElementById("servidor-actions");
  const show = (el, visible) => {
    if (el) el.style.display = visible ? "" : "none";
  };
  show(loading, state === "loading");
  show(errorBox, state === "error");
  if (state === "error" && errorText2) {
    errorText2.textContent = errorMessage || "No se pudo cargar el estado del servidor.";
  }
  if (state !== "ready") {
    show(uptime, false);
    show(integrity, false);
    show(placeholder, false);
  } else {
    show(uptime, true);
  }
  show(actions, state !== "loading");
}
function serverPanelForbidden(deps) {
  deps = resolveDeps2(deps);
  const serverModeKnown3 = deps.getServerModeKnown ? deps.getServerModeKnown() : false;
  const serverMode4 = deps.getServerMode ? deps.getServerMode() : false;
  return document.body.dataset.serverMode === "off" || serverModeKnown3 && !serverMode4;
}
function serverPanelAllowed(deps) {
  deps = resolveDeps2(deps);
  const serverMode4 = deps.getServerMode ? deps.getServerMode() : false;
  return serverMode4 === true && document.body.dataset.serverMode !== "off";
}
var serverDashboardLoading = false;
var serverDashboardPending = false;
var pillTransferSlots = [];
function _resetServerDashboardForTests() {
  serverDashboardLoading = false;
  serverDashboardPending = false;
  pillTransferSlots = [];
}
var LOAD_SERVER_DASHBOARD_DEPS = [
  "getServerMode",
  "getServerModeKnown",
  "getOutgoingContactInvites",
  "getLastContactsCache",
  "getPendingSharesState",
  "getTransferState",
  "api",
  "escapeHtml",
  "shortContactURL",
  "shortContactDID",
  "formatBytes",
  "displayContactName",
  "contactStateLabel",
  "contactTypeLabel",
  "contactDetailStateLabel",
  "isAcceptedContact",
  "buildCollaboratorModel",
  "renderSharedProjects",
  "hasActiveInlineEdit",
  "captureDashboardDetails",
  "restoreDashboardDetails",
  "renderConnectionPresence",
  "dejarDeAlojar",
  "forzarSync",
  "inviteContact",
  "showCollaboratorLogs",
  "deleteContactMutual",
  "loadPendingInboxPanel",
  "startInboxPolling",
  "renderPendingSharesInConexiones",
  "renderPendingProjectShares"
];
async function loadServerDataFolder(deps) {
  deps = resolveDeps2(deps);
  for (const key of ["api", "formatBytes", "escapeHtml", "hubCapacityReason", "renderCapacityWarning", "setFieldErrorState"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-dashboard] missing required dep: " + key);
    }
  }
  try {
    const resp = await deps.api("/api/server/data-folder");
    if (!resp || !resp.ok) return;
    const d = await resp.json();
    const input = document.getElementById("data-folder-path");
    if (input && d.path) {
      input.value = d.path;
      input.title = d.path;
    }
    const usage = document.getElementById("data-folder-usage");
    if (usage) {
      const total = d.total_bytes || 0;
      const used = total > 0 ? Math.max(0, total - (d.free_bytes || 0)) : 0;
      usage.textContent = `Uso: ${deps.formatBytes(used)} de ${deps.formatBytes(total)}`;
    }
    const capacityEl = document.getElementById("data-folder-capacity");
    if (capacityEl) {
      const capacityInfo = {
        capacity_warning: d.capacity_warning === true || d.can_host === false,
        can_host: d.can_host,
        message: deps.hubCapacityReason(d)
      };
      const warningHtml = deps.renderCapacityWarning(capacityInfo, deps.escapeHtml);
      capacityEl.innerHTML = warningHtml;
      capacityEl.classList.toggle("u-js-hidden", !warningHtml);
    }
    const msgs = [];
    if (d.writable === false) msgs.push("La ruta no es escribible");
    const threshold = 1 * 1024 * 1024 * 1024;
    if (d.free_bytes > 0 && d.free_bytes < threshold) msgs.push("Espacio libre bajo (menos de 1 GB)");
    if (d.is_unc) msgs.push("Parece una ruta de red (UNC). Contin\xFAa bajo tu responsabilidad.");
    deps.setFieldErrorState("data-folder-path", "data-folder-error", msgs.length ? msgs.join(" \xB7 ") : "");
  } catch (e) {
    console.error("[loadServerDataFolder]", e);
  }
}
function renderConnectionBlocks(remoteProjects, deps) {
  deps = resolveDeps2(deps);
  for (const key of ["getTransferState", "renderConnectionPresence", "formatBytes"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-dashboard] missing required dep: " + key);
    }
  }
  const byId = new Map((remoteProjects || []).map((rp) => [rp.id, rp]));
  pillTransferSlots = [];
  document.querySelectorAll("#dash-projects .project-card[data-role]").forEach((card) => {
    const role = card.getAttribute("data-role");
    if (role === "remote") {
      const id = parseInt(card.getAttribute("data-remote-id") || card.getAttribute("data-project-id"), 10);
      const rp = byId.get(id);
      if (rp) deps.renderConnectionPresence(rp);
      pillTransferSlots.push({ lineId: `conn-progress-remote-${id}`, barId: `conn-bar-remote-${id}`, storeKey: String(id) });
    } else if (role === "owner") {
      const id = card.getAttribute("data-project-id");
      paintOwnerPillSlot(id);
      pillTransferSlots.push({ lineId: `conn-progress-owner-${id}`, barId: `conn-bar-owner-${id}`, storeKey: null });
    }
  });
  document.querySelectorAll("#servidor-projects .project-card[data-role]").forEach((card) => {
    const role = card.getAttribute("data-role");
    if (role === "remote") {
      const id = parseInt(card.getAttribute("data-remote-id") || card.getAttribute("data-project-id"), 10);
      const rp = byId.get(id);
      if (rp) deps.renderConnectionPresence(rp);
      pillTransferSlots.push({ lineId: `conn-progress-remote-${id}`, barId: `conn-bar-remote-${id}`, storeKey: String(id) });
    } else if (role === "owner") {
      const id = card.getAttribute("data-project-id");
      paintOwnerPillSlot(id);
      pillTransferSlots.push({ lineId: `conn-progress-owner-${id}`, barId: `conn-bar-owner-${id}`, storeKey: null });
    }
  });
  renderConnectionBlocksState(deps.getTransferState(), deps);
}
function paintOwnerPillSlot(id) {
  const el = document.getElementById(`conn-presence-owner-${id}`);
  if (!el) return;
  el.textContent = "Local";
  el.title = "Proyecto local en este equipo: siempre disponible, no necesita conexi\xF3n.";
  el.setAttribute("aria-label", "Proyecto local");
}
function renderConnectionBlocksState(state, deps) {
  deps = resolveDeps2(deps);
  for (const key of ["formatBytes"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-dashboard] missing required dep: " + key);
    }
  }
  pillTransferSlots.forEach((slot) => {
    const line = document.getElementById(slot.lineId);
    const fill = document.getElementById(slot.barId);
    if (!line) return;
    const st = slot.storeKey !== null ? state[slot.storeKey] : null;
    const isActivePhase = Boolean(st && (st.phase === "push" || st.phase === "pull") && st.active !== false && !st.idle);
    if (isActivePhase) {
      const pct = st.total > 0 ? Math.min(100, Math.round(st.bytes * 100 / st.total)) : null;
      const via = st.transport === "p2p" ? " (P2P)" : "";
      const isPush = st.phase === "push";
      const isPull = st.phase === "pull";
      const bytes = Number(st.bytes) || 0;
      const hasBytes = st.bytes != null || st.total != null;
      line.dataset.direction = isPush ? "push" : isPull ? "pull" : "";
      const dirIcon = isPush ? "\u2191 " : isPull ? "\u2193 " : "";
      line.textContent = `${dirIcon}${isPush ? "Enviando" : "Recibiendo"}${via}` + (pct !== null ? ` \xB7 ${pct}%` : "") + (hasBytes ? ` \xB7 ${deps.formatBytes(bytes)}` + (st.total > 0 ? ` / ${deps.formatBytes(st.total)}` : "") : " \xB7 iniciando...");
      if (fill) {
        fill.classList.toggle("is-push", isPush);
        fill.classList.toggle("is-pull", isPull);
        if (fill.classList.contains("progress-ring")) {
          if (pct === null) {
            fill.classList.add("indeterminate");
            fill.style.setProperty("--progress", "25%");
          } else {
            fill.classList.remove("indeterminate");
            fill.style.setProperty("--progress", pct + "%");
          }
        } else {
          if (pct === null) {
            fill.classList.add("indeterminate");
            fill.style.width = "30%";
          } else {
            fill.classList.remove("indeterminate");
            fill.style.width = pct + "%";
          }
        }
      }
    } else {
      line.textContent = "Sin actividad";
      line.dataset.direction = "";
      if (fill) {
        fill.classList.remove("indeterminate", "is-push", "is-pull");
        if (fill.classList.contains("progress-ring")) {
          fill.style.setProperty("--progress", "0%");
        } else {
          fill.style.width = "0%";
        }
      }
    }
  });
}
async function loadServerDashboard(deps) {
  deps = resolveDeps2(deps);
  for (const key of ["getServerMode", "getServerModeKnown", "getOutgoingContactInvites", "getLastContactsCache", "getPendingSharesState", "getTransferState", "api", "escapeHtml", "shortContactURL", "shortContactDID", "formatBytes", "displayContactName", "contactStateLabel", "contactTypeLabel", "contactDetailStateLabel", "isAcceptedContact", "buildCollaboratorModel", "renderSharedProjects", "hasActiveInlineEdit", "captureDashboardDetails", "restoreDashboardDetails", "renderConnectionPresence", "dejarDeAlojar", "forzarSync", "inviteContact", "showCollaboratorLogs"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-dashboard] missing required dep: " + key);
    }
  }
  if (typeof deps.PRESENCE_WINDOW_MS !== "number") {
    throw new TypeError("[server-dashboard] missing required dep: PRESENCE_WINDOW_MS");
  }
  if (serverPanelForbidden(deps)) {
    const forbiddenMgmt = document.getElementById("dashboard-server-mgmt");
    if (forbiddenMgmt) forbiddenMgmt.classList.add("hidden");
    serverDashboardPending = false;
    return;
  }
  if (serverDashboardLoading) {
    serverDashboardPending = true;
    return;
  }
  serverDashboardLoading = true;
  const mgmt = document.getElementById("dashboard-server-mgmt");
  const projectsEl = document.getElementById("servidor-projects");
  const contactsEl = document.getElementById("servidor-contacts");
  const integrityEl = document.getElementById("servidor-integrity");
  const integrityText = document.getElementById("servidor-integrity-text");
  const placeholder = document.getElementById("servidor-placeholder");
  const statProjects = document.getElementById("stat-server-projects");
  const statContacts = document.getElementById("stat-server-contacts");
  try {
    if (mgmt && serverPanelAllowed(deps)) mgmt.classList.remove("hidden");
    renderServerDashboardState("loading");
    const [rpRes, integrityRes] = await Promise.all([
      deps.api("/api/remote-projects"),
      deps.api("/api/db/integrity")
    ]);
    const remoteProjects = rpRes && rpRes.ok ? await rpRes.json().catch(() => []) || [] : [];
    const activeRemoteProjects = (remoteProjects || []).filter((rp) => !rp.revoked_at);
    const rulesEl = document.getElementById("server-rules-list");
    if (rulesEl) {
      const ruleLabels = { persistent: "Persistente", project: "Proyecto", include: "Proyecto", exclude: "Excluir" };
      const lines = [];
      for (const rp of activeRemoteProjects) {
        try {
          const projectID = rp.project_id || rp.id;
          const resp = await deps.api("/api/projects/exclusions?project_id=" + projectID + "&view=rules");
          if (!resp.ok) continue;
          for (const rule of await resp.json() || []) {
            const label = ruleLabels[rule.rule] || rule.rule;
            const origin = rule.source === "global" ? "general" : "proyecto";
            lines.push(deps.escapeHtml(rule.ext) + " \u2192 " + deps.escapeHtml(label) + " (" + origin + ")");
          }
        } catch (e) {
        }
      }
      rulesEl.innerHTML = lines.length ? lines.map((line) => '<span class="text-muted text-xs">' + line + "</span>").join("") : '<span class="text-muted text-xs">Sin reglas por extensi\xF3n</span>';
    }
    const integrity = integrityRes && integrityRes.ok ? await integrityRes.json().catch(() => null) : null;
    if (projectsEl) {
      if (activeRemoteProjects.length === 0) {
        projectsEl.innerHTML = "";
      } else {
        projectsEl.innerHTML = activeRemoteProjects.map((p) => {
          const name = deps.escapeHtml(p.name || p.project_name || "");
          const memberCount = p.member_count || 0;
          const pLastSeen = p.last_seen_at ? Date.parse(p.last_seen_at) : NaN;
          const pReachable = !Number.isNaN(pLastSeen) && Date.now() - pLastSeen <= deps.PRESENCE_WINDOW_MS;
          const lastSeenText = p.last_seen_at ? new Date(p.last_seen_at).toLocaleString("es-ES") : "\u2014";
          const detailsHtml = `
                        <details style="margin-top:6px;">
                            <summary style="cursor:pointer;font-weight:600;font-size:var(--fs-xs);color:var(--text);">Informaci\xF3n del proyecto</summary>
                            <div style="margin-top:4px;font-size:var(--fs-xs);color:var(--text-secondary);display:grid;gap:2px;">
                                    ${p.project_id != null ? `<div><span class="label" style="color:var(--text);font-weight:600;">ID proyecto:</span> ${deps.escapeHtml(String(p.project_id))}</div>` : ""}
                                <div><span class="label" style="color:var(--text);font-weight:600;">Miembros:</span> ${deps.escapeHtml(String(memberCount))}</div>
                                <div><span class="label" style="color:var(--text);font-weight:600;">\xDAltima se\xF1al:</span> ${deps.escapeHtml(lastSeenText)}</div>
                                ${p.server_url ? `<div><span class="label" style="color:var(--text);font-weight:600;">Servidor/URL:</span> <code title="${deps.escapeHtml(String(p.server_url))}">${deps.escapeHtml(deps.shortContactURL(String(p.server_url)))}</code></div>` : ""}
                                ${p.tailcat_addr ? `<div><span class="label" style="color:var(--text);font-weight:600;">Tailcat:</span> <code title="${deps.escapeHtml(String(p.tailcat_addr))}">${deps.escapeHtml(deps.shortContactURL(String(p.tailcat_addr)))}</code></div>` : ""}
                                <div><span class="label" style="color:var(--text);font-weight:600;">Estado:</span> ${pReachable ? "Alcanzable" : "Sin se\xF1al reciente"}</div>
                                ${p.has_files === false ? `<div class="text-warning text-xs">Sin copia de archivos en el custodio. El propietario debe estar disponible para entregarlos.</div>` : ""}
                            </div>
                        </details>`;
          return `<div class="dash-card project-card" data-role="remote" data-project-id="${p.id}" data-remote-id="${p.id}">
                        <div class="dash-card-head">
                            <div class="dash-card-head-main">
                                <div class="dash-card-identity">
                                    <span class="dash-card-name" title="${name}">${name}</span>
                                    <span class="badge badge-secondary dash-role-badge">alojado</span>
                                    <span class="text-secondary" style="font-size:var(--fs-xs);white-space:nowrap;">${memberCount} miembros</span>
                                </div>
                                <div class="dash-card-status">
                                    <span class="conn-presence" id="conn-presence-remote-${p.id}"></span>
                                    <span id="conn-progress-remote-${p.id}">Sin actividad</span>
                                    <span class="progress-ring" id="conn-bar-remote-${p.id}" aria-hidden="true"></span>
                                </div>
                            </div>
                            <div class="dash-card-actions">
                                <button class="btn btn-primary btn-sm dash-icon-btn project-forzar-btn" data-remote-id="${p.id}" ${pReachable ? "" : "disabled"} title="Forzar sincronizaci\xF3n" aria-label="Forzar sincronizaci\xF3n">\u21BB</button>
                                <span class="dash-action-sep" aria-hidden="true"></span>
                                <button class="btn btn-danger btn-sm dash-icon-btn project-dejar-btn" data-remote-id="${p.id}" data-global-id="${p.global_project_id ? deps.escapeHtml(String(p.global_project_id)) : ""}" title="Dejar de alojar" aria-label="Dejar de alojar">\u{1F5D1}</button>
                            </div>
                        </div>
                        ${detailsHtml}
                    </div>`;
        }).join("");
        projectsEl.querySelectorAll(".project-dejar-btn").forEach((btn) => {
          btn.addEventListener("click", () => deps.dejarDeAlojar(btn.dataset.globalId || parseInt(btn.dataset.remoteId, 10)));
        });
        projectsEl.querySelectorAll(".project-forzar-btn").forEach((btn) => {
          btn.addEventListener("click", () => {
            const rid = parseInt(btn.dataset.remoteId, 10);
            if (!btn.disabled) deps.forzarSync(rid);
          });
        });
      }
    }
    if (statProjects) statProjects.textContent = activeRemoteProjects.length;
    let serverContacts = [];
    try {
      const contactsResp = await deps.api("/api/contacts/");
      if (contactsResp.ok) {
        serverContacts = await contactsResp.json();
      }
    } catch (e) {
      console.warn("[loadServerDashboard] Failed to load contacts:", e);
    }
    const now = Date.now();
    const serverSharedByContact = /* @__PURE__ */ new Map();
    await Promise.all((serverContacts || []).filter((c) => c && deps.isAcceptedContact(c)).map(async (contact) => {
      try {
        const response = await deps.api("/api/contacts/" + contact.id + "/shared-projects");
        if (response.ok) serverSharedByContact.set(contact.id, await response.json());
      } catch (e) {
      }
    }));
    const modeledCollaborators = deps.buildCollaboratorModel(serverContacts, activeRemoteProjects, now, deps.PRESENCE_WINDOW_MS, serverSharedByContact);
    const collaborators = modeledCollaborators.filter((col) => {
      if (!col.contactId) return true;
      const contact = (serverContacts || []).find((c) => c && c.id === col.contactId);
      return !contact || deps.isAcceptedContact(contact);
    });
    if (contactsEl) {
      const hostedContactIds = new Set(collaborators.map((col) => col.contactId).filter((id) => id));
      const userContacts = serverContacts.filter((c) => c && !hostedContactIds.has(c.id) && (c.kind || "user") !== "server");
      const collaboratorHtml = collaborators.map((col) => {
        const displayName = col.displayName || "Colaborador sin nombre";
        const presenceLabel = col.presence.state === "alcanzable" ? "\u25CF Alcanzable" : col.presence.state === "sin-senal" ? "\u25CB Sin se\xF1al" : "\u2014 Nunca";
        const lastSync = col.presence.lastSeen ? col.presence.lastSeen.toLocaleString("es-ES") : "\u2014";
        const contactId = col.contactId || 0;
        const inviteSent = deps.getOutgoingContactInvites().has(contactId);
        const collabContact = (deps.getLastContactsCache() || []).find((c) => c.id === contactId);
        const collabUserId = collabContact ? collabContact.remote_user_id : 0;
        const isServerPeer = true;
        const deleteBtn = contactId ? `<button class="btn btn-danger btn-sm dash-icon-btn contact-delete-btn" data-contact-id="${contactId}" title="Eliminar colaborador" aria-label="Eliminar colaborador">\u{1F5D1}</button>` : "";
        const logsBtn = collabUserId ? `<button class="btn btn-outline btn-sm dash-icon-btn contact-logs-btn" data-contact-id="${contactId}" data-user-id="${collabUserId}" title="Ver registros" aria-label="Ver registros">\u{1F4CB}</button>` : "";
        const actionsSep = logsBtn && deleteBtn ? `<span class="dash-action-sep" aria-hidden="true"></span>` : "";
        const details = `
                    <details style="margin-top:6px;">
                        <summary style="cursor:pointer;font-weight:600;font-size:var(--fs-xs);color:var(--text);">Informaci\xF3n del contacto</summary>
                        <div style="margin-top:4px;font-size:var(--fs-xs);color:var(--text-secondary);display:grid;gap:2px;">
                            <div><span class="label" style="color:var(--text);font-weight:600;">Nombre:</span> ${deps.escapeHtml(displayName)}</div>
                            ${collabContact && collabContact.did ? `<div><span class="label" style="color:var(--text);font-weight:600;">Identidad:</span> <code title="${deps.escapeHtml(collabContact.did)}">${deps.escapeHtml(deps.shortContactDID(collabContact.did))}</code></div>` : ""}
                            ${collabContact && collabContact.server_url ? `<div><span class="label" style="color:var(--text);font-weight:600;">Servidor:</span> <code title="${deps.escapeHtml(collabContact.server_url)}">${deps.escapeHtml(deps.shortContactURL(collabContact.server_url))}</code></div>` : ""}
                            ${collabContact && collabContact.tailcat_addr ? `<div><span class="label" style="color:var(--text);font-weight:600;">Tailcat:</span> <code title="${deps.escapeHtml(collabContact.tailcat_addr)}">${deps.escapeHtml(deps.shortContactURL(collabContact.tailcat_addr))}</code></div>` : ""}
                            <div><span class="label" style="color:var(--text);font-weight:600;">Proyectos alojados:</span> ${col.hostedCount}</div>
                            <div><span class="label" style="color:var(--text);font-weight:600;">Presencia:</span> ${deps.escapeHtml(presenceLabel)}</div>
                            <div><span class="label" style="color:var(--text);font-weight:600;">\xDAltima sincronizaci\xF3n:</span> ${deps.escapeHtml(lastSync)}</div>
                            ${collabContact ? `<div><span class="label" style="color:var(--text);font-weight:600;">Estado:</span> ${collabContact.verified_at ? "Verificado" : "Sin verificar"}</div>` : ""}
                        </div>
                        ${deps.renderSharedProjects(serverSharedByContact.get(contactId) || {}, collabContact || { kind: "server" })}
                    </details>`;
        return `
                    <div class="contact-card collab-row" data-contact-id="${contactId}" data-peer-key="${deps.escapeHtml(col.peerKey)}">
                        <div class="dash-card-head contact-header" style="margin-bottom:0;">
                            <div class="dash-card-head-main">
                                <div class="dash-card-identity">
                                    <span class="collab-name dash-card-name" style="font-weight:600;" title="${deps.escapeHtml(displayName)}">${deps.escapeHtml(displayName)}</span>
                                    <span class="badge badge-secondary dash-role-badge" title="Autoridad de los proyectos alojados">Propietario</span>
                                </div>
                                <div class="dash-card-status">
                                    <span class="collab-count">${col.hostedCount} proyectos</span>
                                    <span class="collab-presence" title="${deps.escapeHtml(lastSync)}">${presenceLabel}</span>
                                </div>
                            </div>
                            <div class="dash-card-actions">
                                ${logsBtn}${actionsSep}${deleteBtn}
                            </div>
                        </div>
                        ${details}
                    </div>
                `;
      }).join("");
      const usersHtml = userContacts.map((c) => {
        const name = deps.displayContactName(c);
        const state = deps.contactStateLabel(c);
        const addr = c.server_url ? deps.shortContactURL(c.server_url) : c.tailcat_addr ? deps.shortContactURL(c.tailcat_addr) : "";
        const details = `
                    <details style="margin-top:6px;">
                        <summary style="cursor:pointer;font-weight:600;font-size:var(--fs-xs);color:var(--text);">Informaci\xF3n del contacto</summary>
                        <div style="margin-top:4px;font-size:var(--fs-xs);color:var(--text-secondary);display:grid;gap:2px;">
                            <div><span class="label" style="color:var(--text);font-weight:600;">Nombre:</span> ${deps.escapeHtml(name)}</div>
                            <div><span class="label" style="color:var(--text);font-weight:600;">Tipo:</span> ${deps.contactTypeLabel(c)}</div>
                            ${c.did ? `<div><span class="label" style="color:var(--text);font-weight:600;">Identidad:</span> <code title="${deps.escapeHtml(c.did)}">${deps.escapeHtml(deps.shortContactDID(c.did))}</code></div>` : ""}
                            ${c.server_url ? `<div><span class="label" style="color:var(--text);font-weight:600;">Servidor:</span> <code title="${deps.escapeHtml(c.server_url)}">${deps.escapeHtml(deps.shortContactURL(c.server_url))}</code></div>` : ""}
                            ${c.tailcat_addr ? `<div><span class="label" style="color:var(--text);font-weight:600;">Tailcat:</span> <code title="${deps.escapeHtml(c.tailcat_addr)}">${deps.escapeHtml(deps.shortContactURL(c.tailcat_addr))}</code></div>` : ""}
                            ${c.last_seen ? `<div><span class="label" style="color:var(--text);font-weight:600;">\xDAltima actividad:</span> ${deps.escapeHtml(new Date(c.last_seen).toLocaleString("es-ES"))}</div>` : ""}
                            <div><span class="label" style="color:var(--text);font-weight:600;">Estado:</span> ${deps.contactDetailStateLabel(c)}</div>
                        </div>
                    </details>`;
        return `
                    <div class="contact-card collab-row" data-contact-id="${c.id}">
                        <div class="dash-card-head contact-header" style="margin-bottom:0;">
                            <div class="dash-card-head-main">
                                <div class="dash-card-identity">
                                    <span class="collab-name dash-card-name" style="font-weight:600;" title="${deps.escapeHtml(name)}">${deps.escapeHtml(name)}</span>
                                    <span class="badge badge-secondary dash-role-badge">Usuario</span>
                                </div>
                                <div class="dash-card-status">
                                    <span class="collab-presence">${state}</span>
                                    ${addr ? `<span class="collab-last-sync" title="${deps.escapeHtml(addr)}">${deps.escapeHtml(addr)}</span>` : ""}
                                </div>
                            </div>
                            <div class="dash-card-actions">
                                <span class="dash-action-sep" aria-hidden="true"></span>
                                <button class="btn btn-danger btn-sm dash-icon-btn contact-delete-btn" data-contact-id="${c.id}" title="Eliminar este usuario del servidor" aria-label="Eliminar usuario">\u{1F5D1}</button>
                            </div>
                        </div>
                        ${details}
                    </div>
                `;
      }).join("");
      if (!deps.hasActiveInlineEdit(contactsEl)) {
        const contactDetails = deps.captureDashboardDetails(contactsEl);
        contactsEl.innerHTML = collaboratorHtml + usersHtml;
        deps.restoreDashboardDetails(contactsEl, contactDetails);
        contactsEl.querySelectorAll(".contact-invite-btn").forEach((btn) => {
          btn.addEventListener("click", () => {
            const cid = btn.dataset.contactId;
            if (cid) deps.inviteContact(parseInt(cid, 10));
          });
        });
        contactsEl.querySelectorAll(".contact-logs-btn").forEach((btn) => {
          btn.addEventListener("click", () => {
            const uid = parseInt(btn.dataset.userId, 10);
            if (uid) deps.showCollaboratorLogs(uid);
          });
        });
        contactsEl.querySelectorAll(".contact-delete-btn").forEach((btn) => {
          btn.addEventListener("click", () => {
            const cid = parseInt(btn.dataset.contactId, 10);
            if (cid) deps.deleteContactMutual(cid);
          });
        });
      }
    }
    if (statContacts) statContacts.textContent = serverContacts.length;
    if (integrity && integrityEl && integrityText) {
      const findings = integrity.findings || integrity.Findings || [];
      if (findings.length === 0) {
        integrityText.textContent = "Sin hallazgos";
      } else {
        integrityText.innerHTML = findings.map((f) => {
          const desc = f && (f.description || f.detail || f.msg) ? f.description || f.detail || f.msg : f && f.table ? `${f.table}#${f.id} ${f.kind || ""}`.trim() : String(f);
          return `<div>${deps.escapeHtml(desc)}</div>`;
        }).join("");
      }
      integrityEl.classList.remove("u-js-hidden");
      integrityEl.style.display = "";
    }
    if (placeholder) {
      placeholder.style.display = activeRemoteProjects.length === 0 && serverContacts.length === 0 ? "" : "none";
    }
    renderServerDashboardState("ready");
    deps.loadPendingInboxPanel();
    deps.startInboxPolling();
    renderConnectionBlocks(activeRemoteProjects, deps);
    deps.renderPendingSharesInConexiones(deps.getPendingSharesState());
    deps.renderPendingProjectShares(deps.getPendingSharesState());
    loadServerDataFolder(deps);
  } catch (e) {
    console.error("[loadServerDashboard] Error:", e);
    renderServerDashboardState("error", `No se pudo cargar el estado del servidor${e && e.message ? ` (${e.message})` : ""}.`);
  } finally {
    serverDashboardLoading = false;
    const lateMgmt = document.getElementById("dashboard-server-mgmt");
    if (serverPanelForbidden(deps) && lateMgmt) lateMgmt.classList.add("hidden");
    if (serverDashboardPending) {
      serverDashboardPending = false;
      if (!serverPanelForbidden(deps)) loadServerDashboard(deps).catch(() => {
      });
    }
  }
}

// web/static/features/server/server-connections.js
function resolveDeps3(deps) {
  return Object.assign({
    api: apiRaw,
    showToast,
    confirm: (msg) => confirm(msg),
    setServerModeState,
    setServerModeKnownState,
    updateServerModeUI,
    setSyncToastServerMode: setServerMode,
    loadAutostartSetting,
    loadAutoSyncIntervalSetting,
    loadSyncToastSilenced,
    browsePickerState: browsePickerState2,
    refreshBrowseSuggestions,
    trapFocus,
    ConfirmationModal,
    closeModal,
    loadContacts,
    loadDashboard,
    fetchImpl: (url, opts) => fetch(url, opts),
    probeServerHealth
  }, deps);
}
async function setServerMode2(enabled, deps) {
  deps = resolveDeps3(deps);
  for (const key of ["api", "showToast", "confirm", "setServerModeState", "setServerModeKnownState", "updateServerModeUI"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-connections] missing required dep: " + key);
    }
  }
  const msg = "Este nodo guarda, sirve y parka; decide la autoridad. Requiere reinicio.";
  if (!deps.confirm(msg)) return false;
  try {
    const resp = await deps.api("/api/network/?action=set_server_mode", { method: "POST", body: JSON.stringify({ enabled }) });
    if (resp && resp.ok) {
      deps.showToast("Cambio guardado: reinicia para aplicar", "info");
      deps.setServerModeState(enabled);
      deps.setServerModeKnownState(true);
      document.body.dataset.serverMode = enabled ? "on" : "off";
      deps.updateServerModeUI();
    } else {
      deps.showToast("No se pudo activar el modo servidor. Comprueba la conexi\xF3n y vuelve a intentarlo.", "error");
    }
  } catch (e) {
    console.error("[setServerMode] Error:", e);
    deps.showToast("No se pudo activar el modo servidor. Comprueba la conexi\xF3n y vuelve a intentarlo.", "error");
  }
  return enabled;
}
async function syncServerMode(deps) {
  deps = resolveDeps3(deps);
  for (const key of ["api", "setServerModeState", "setServerModeKnownState", "setSyncToastServerMode", "updateServerModeUI", "loadAutostartSetting", "loadAutoSyncIntervalSetting", "loadSyncToastSilenced"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-connections] missing required dep: " + key);
    }
  }
  try {
    const statusResp = await deps.api("/api/network/status");
    if (statusResp.ok) {
      const status = await statusResp.json();
      const serverMode4 = status.server_mode === true;
      deps.setServerModeState(serverMode4);
      deps.setServerModeKnownState(true);
      document.body.dataset.serverMode = serverMode4 ? "on" : "off";
      deps.setSyncToastServerMode(serverMode4);
      deps.updateServerModeUI();
      deps.loadAutostartSetting();
      deps.loadAutoSyncIntervalSetting();
      if (serverMode4) deps.loadSyncToastSilenced();
    }
  } catch (e) {
    console.error("[syncServerMode] server mode check failed:", e);
  }
}
function setupServerPathPicker(inputId, listId, markId, opts, deps) {
  deps = resolveDeps3(deps);
  for (const key of ["refreshBrowseSuggestions"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-connections] missing required dep: " + key);
    }
  }
  const input = document.getElementById(inputId);
  if (!input || input.dataset.pickerWired) return;
  if (!deps || !deps.browsePickerState || typeof deps.browsePickerState !== "object") {
    throw new TypeError("[server-connections] missing required dep: browsePickerState");
  }
  input.dataset.pickerWired = "1";
  deps.browsePickerState[inputId] = { ctl: null, t: null, allowMissing: !!(opts && opts.allowMissing) };
  input.addEventListener("input", () => {
    const st = deps.browsePickerState[inputId];
    clearTimeout(st.t);
    st.t = setTimeout(() => deps.refreshBrowseSuggestions(inputId, listId, markId), 180);
  });
}
async function probeServerHealth(serverUrl, deps) {
  deps = resolveDeps3(deps);
  const fetchImpl = deps && deps.fetchImpl || ((url, opts) => fetch(url, opts));
  const base = String(serverUrl || "").trim().replace(/\/+$/, "");
  if (!base) return null;
  const ctl = new AbortController();
  const timer = setTimeout(() => ctl.abort(), 1e4);
  try {
    const resp = await fetchImpl(base + "/api/health", { credentials: "omit", signal: ctl.signal });
    if (!resp.ok) return null;
    return await resp.json().catch(() => null);
  } catch (e) {
    console.warn("[probeServerHealth] failed:", e && e.message ? e.message : e);
    return null;
  } finally {
    clearTimeout(timer);
  }
}
var SERVER_SHARE_PREFIX = "espejosync://server/";
function encodeBase64Url(text) {
  const bytes = new TextEncoder().encode(text);
  let binary = "";
  bytes.forEach((b) => {
    binary += String.fromCharCode(b);
  });
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}
function decodeBase64Url(value) {
  const padded = value.replace(/-/g, "+").replace(/_/g, "/") + "=".repeat((4 - value.length % 4) % 4);
  const binary = atob(padded);
  const bytes = Uint8Array.from(binary, (c) => c.charCodeAt(0));
  return new TextDecoder().decode(bytes);
}
function parseServerShareLink(raw) {
  const value = String(raw || "").trim();
  if (!value) return null;
  if (value.indexOf(SERVER_SHARE_PREFIX) === 0) {
    try {
      const parsed = JSON.parse(decodeBase64Url(value.slice(SERVER_SHARE_PREFIX.length)));
      return parsed && typeof parsed === "object" ? parsed : null;
    } catch (e) {
      return null;
    }
  }
  if (/^https?:\/\//i.test(value)) {
    return { role: "Servidor", server_url: value, did: "", name: "" };
  }
  return null;
}
function showAddServerModal(deps) {
  deps = resolveDeps3(deps);
  for (const key of ["trapFocus"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-connections] missing required dep: " + key);
    }
  }
  const modal = document.getElementById("add-server-modal");
  if (!modal) return;
  const trigger = document.activeElement;
  if (trigger && trigger.id) modal.querySelector(".modal-content").dataset.triggerId = trigger.id;
  const input = document.getElementById("add-server-link");
  if (input) input.value = "";
  const err = document.getElementById("add-server-error");
  if (err) {
    err.textContent = "";
    err.classList.add("hidden");
  }
  modal.classList.add("active");
  deps.trapFocus(modal);
  if (input) input.focus();
}
async function addServerFromLink(deps) {
  deps = resolveDeps3(deps);
  for (const key of ["api", "showToast", "closeModal", "loadContacts", "loadDashboard"]) {
    if (typeof deps[key] !== "function") {
      throw new TypeError("[server-connections] missing required dep: " + key);
    }
  }
  if (!deps || !deps.ConfirmationModal || typeof deps.ConfirmationModal.show !== "function") {
    throw new TypeError("[server-connections] missing required dep: ConfirmationModal");
  }
  const errEl = document.getElementById("add-server-error");
  const setError = (message) => {
    if (!errEl) return;
    errEl.textContent = message || "";
    errEl.classList.toggle("hidden", !message);
  };
  setError("");
  const input = document.getElementById("add-server-link");
  const payload = parseServerShareLink(input ? input.value : "");
  if (!payload || !payload.server_url) {
    setError("Pega un enlace de servidor v\xE1lido.");
    return;
  }
  const serverUrl = safeServerUrl(payload.server_url);
  if (!serverUrl) {
    setError("La URL del servidor no es v\xE1lida: usa http:// o https://.");
    return;
  }
  let health = null;
  let usedTailcat = false;
  if (payload.tailcat_addr) {
    usedTailcat = true;
  } else {
    const probe = typeof deps.probeServerHealth === "function" && deps.probeServerHealth !== probeServerHealth ? deps.probeServerHealth : (url) => probeServerHealth(url, deps);
    health = await probe(serverUrl);
    if (!health) {
      setError("No se pudo alcanzar el servidor indicado. Comprueba la URL, el puerto y que el servidor est\xE9 en marcha y accesible desde esta red.");
      return;
    }
    if (health.server_mode !== true) {
      setError("El destino no es un servidor EspejoSync en modo servidor.");
      return;
    }
  }
  const did = String(payload.did || "").trim();
  if (!did) {
    setError("El enlace no incluye el token de identidad del servidor. Pide un enlace nuevo.");
    return;
  }
  const name = String(payload.name || "Servidor").trim() || "Servidor";
  const serverIp = (() => {
    try {
      const url = new URL(serverUrl);
      return url.hostname;
    } catch (e) {
      return serverUrl;
    }
  })();
  const confirmMsg = `\xBFA\xF1adir el servidor "${name}" (${serverIp}) a tus contactos?

DID: ${did}`;
  const confirmed = await deps.ConfirmationModal.show(confirmMsg, {
    title: "Confirmar a\xF1adir servidor",
    confirmText: "A\xF1adir",
    variant: "primary"
  });
  if (!confirmed) {
    return;
  }
  try {
    const resp = await deps.api("/api/contacts/", {
      method: "POST",
      body: JSON.stringify({
        did,
        display_name: name,
        server_url: serverUrl,
        tailcat_addr: payload.tailcat_addr || "",
        kind: "server"
      })
    });
    if (!resp.ok) {
      const body = await resp.json().catch(() => ({}));
      setError(body.error || "No se pudo enviar la solicitud (" + resp.status + ")");
      return;
    }
    const data = await resp.json().catch(() => ({}));
    deps.closeModal("add-server-modal");
    if (data.merged) {
      deps.showToast("Servidor ya a\xF1adido: solicitud reenviada al servidor", "info");
    } else if (data.delivery === "deferred") {
      deps.showToast("Servidor guardado. No hay una direcci\xF3n alcanzable ahora: la solicitud se enviar\xE1 cuando el servidor est\xE9 accesible.", "warning");
    } else {
      deps.showToast("Solicitud enviada al servidor: aparecer\xE1 como servidor cuando la acepte.", "success");
    }
    try {
      await deps.loadContacts();
    } catch (e) {
    }
    try {
      await deps.loadDashboard();
    } catch (e) {
    }
  } catch (e) {
    setError("Error de conexi\xF3n: " + e.message);
  }
}

// web/static/features/users/contact-link.js
var CONTACT_SHARE_PREFIX = "espejosync://contacto/";
function parseContactLink(raw) {
  const value = String(raw || "").trim();
  if (!value) return null;
  if (value.indexOf(CONTACT_SHARE_PREFIX) === 0) {
    try {
      const parsed = JSON.parse(decodeBase64Url(value.slice(CONTACT_SHARE_PREFIX.length)));
      return parsed && typeof parsed === "object" ? parsed : null;
    } catch (e) {
      return null;
    }
  }
  return null;
}

// web/static/features/users/users-contacts.js
function loadDashboardBridge() {
  document.dispatchEvent(new CustomEvent("espejo:load-dashboard"));
}
function loadServerDashboardBridge() {
  document.dispatchEvent(new CustomEvent("espejo:load-server-dashboard"));
}
var users = [];
function showContactShareModal() {
  const modal = document.getElementById("contact-share-modal");
  if (!modal) return;
  const trigger = document.activeElement;
  const content = modal.querySelector(".modal-content");
  if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
  const optIn = document.getElementById("contact-share-optin");
  const cta = document.getElementById("contact-share-generate");
  const output = document.getElementById("contact-share-output");
  const copyBtn = document.getElementById("contact-share-copy");
  const link = document.getElementById("contact-share-link");
  if (optIn) optIn.checked = false;
  if (cta) cta.disabled = true;
  if (output) output.style.display = "none";
  if (copyBtn) copyBtn.style.display = "none";
  if (link) link.value = "";
  modal.classList.add("active");
  trapFocus(modal);
}
function toggleContactShareOptIn(checked) {
  const cta = document.getElementById("contact-share-generate");
  if (cta) cta.disabled = !checked;
}
async function generateContactLink() {
  const optIn = document.getElementById("contact-share-optin");
  if (!optIn || !optIn.checked) return;
  let did = "";
  let name = "";
  try {
    const ir = await apiRaw("/api/identity");
    if (ir.ok) {
      const ij = await ir.json().catch(() => ({}));
      did = ij.user_id || "";
      name = ij.display_name || ij.name || "";
    }
  } catch (e) {
  }
  if (!did) {
    showToast("No se pudo leer la identidad", "error");
    return;
  }
  let tailcatAddr = "";
  let serverUrl = window.location.origin;
  try {
    const nr = await apiRaw("/api/network/status");
    if (nr.ok) {
      const nj = await nr.json().catch(() => ({}));
      tailcatAddr = nj.details && nj.details.tailcat_addr || nj.tailcat_addr || "";
      const lanIp = nj.lan_ip || nj.details && nj.details.lan_ip || "";
      const port = window.location.port || "9091";
      if (lanIp) {
        serverUrl = window.location.protocol + "//" + lanIp + ":" + port;
      }
    }
  } catch (e) {
  }
  if (!tailcatAddr) {
    showToast("Activa Tailcat antes de generar el enlace de contacto", "error");
    return;
  }
  const tailcatPort = window.location.port || "9091";
  const payload = {
    v: 1,
    role: "Contacto",
    did,
    name,
    server_url: serverUrl,
    tailcat_addr: tailcatAddr,
    tailcat_port: tailcatPort
  };
  const linkValue = CONTACT_SHARE_PREFIX + encodeBase64Url(JSON.stringify(payload));
  const link = document.getElementById("contact-share-link");
  if (link) link.value = linkValue;
  const output = document.getElementById("contact-share-output");
  if (output) output.classList.remove("u-js-hidden");
  output.style.display = "";
  const copyBtn = document.getElementById("contact-share-copy");
  if (copyBtn) copyBtn.classList.remove("u-js-hidden");
  copyBtn.style.display = "";
  const cta = document.getElementById("contact-share-generate");
  if (cta) cta.disabled = true;
}
function copyContactLink() {
  const input = document.getElementById("contact-share-link");
  if (!input || !input.value) return;
  const doClose = () => {
    setTimeout(() => closeModal("contact-share-modal"), 300);
  };
  copyToClipboard(input.value).then(() => {
    showToast("Enlace de contacto copiado", "success");
    doClose();
  }).catch(() => {
    input.select();
    showToast("No se pudo copiar el enlace", "error");
  });
}
async function loadUsers() {
  try {
    const myGrid = document.getElementById("my-users-grid");
    const allGrid = document.getElementById("all-users-grid");
    if (myGrid) myGrid.innerHTML = renderSkeletonCards(3);
    if (allGrid) allGrid.innerHTML = renderSkeletonCards(3);
    const [allRes, contactsRes] = await Promise.all([apiRaw("/api/users"), apiRaw("/api/contacts")]);
    users = await allRes.json();
    const contacts = await contactsRes.json();
    renderMyUsers(contacts);
    renderAllUsers();
  } catch (e) {
    console.error("Users error:", e);
  }
}
function renderMyUsers(contacts) {
  const grid = document.getElementById("my-users-grid");
  if (!grid) return;
  if (!contacts || contacts.length === 0) {
    grid.innerHTML = renderEmptyState({ message: "A\xFAn no tienes usuarios conectados" });
    return;
  }
  grid.innerHTML = contacts.map(
    (c) => `<div class="dash-card">
            <div class="dash-card-title">${escapeHtml(String(c.display_name || c.username || ""))}</div>
            <div class="dash-card-meta">Contacto directo</div>
        </div>`
  ).join("");
}
function renderAllUsers() {
  const grid = document.getElementById("all-users-grid");
  if (!grid) return;
  if (!users || users.length === 0) {
    grid.innerHTML = renderEmptyState({ message: "No hay usuarios registrados" });
    return;
  }
  grid.innerHTML = users.map(
    (u) => `<div class="dash-card">
            <div class="dash-card-title">${escapeHtml(String(u.username || ""))}</div>
            <div class="dash-card-meta"><span class="badge ${u.confirmed ? "badge-success" : "badge-warning"}">${u.confirmed ? "Activo" : "Pendiente"}</span></div>
            <div style="margin-top:var(--space-3);display:flex;gap:var(--space-2);">
                ${currentUser && Number(u.id) === Number(currentUser.id) ? "" : `<button class="btn btn-danger btn-sm" data-action="user-delete" data-user-id="${escapeHtml(String(u.id))}">Eliminar</button>`}
            </div>
        </div>`
  ).join("");
}
async function createUser() {
  const username = document.getElementById("new-username").value;
  const password = document.getElementById("new-password").value;
  if (!username || !password) {
    showToast("Nombre y contrase\xF1a requeridos", "warning");
    return;
  }
  try {
    const response = await apiRaw("/api/users/create", {
      method: "POST",
      body: JSON.stringify({ username, password })
    });
    if (response.ok) {
      closeModal("create-user-modal");
      document.getElementById("new-username").value = "";
      document.getElementById("new-password").value = "";
      await loadUsers();
    } else {
      const error = await response.json();
      showToast(error.error || "Error al crear usuario", "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  }
}
async function deleteUser(id) {
  if (!await ConfirmationModal.show("Eliminar este usuario?")) return;
  try {
    const response = await apiRaw(`/api/users/delete?id=${id}`, { method: "DELETE" });
    if (response.ok) await loadUsers();
    else {
      const error = await response.json().catch(() => ({}));
      showToast(error.error || "Error al eliminar", "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  }
}
function renderSharedProjects(data, contact) {
  const theirs = data && data.their_projects_where_i_collaborate || [];
  const mine = data && data.my_projects_where_they_collaborate || [];
  const isServer = !!(contact && contact.kind === "server");
  if (theirs.length === 0 && mine.length === 0) {
    return '<div class="contact-shared-projects-empty"><em>Sin proyectos</em></div>';
  }
  const section = (title, items, role, actionFor) => `
        <div class="shared-projects-section">
            <div class="shared-projects-section-title">${title}</div>
            <ul class="shared-projects-list">
                ${items.length === 0 ? '<li class="shared-project-item"><span class="shared-project-name text-secondary">Ninguno</span></li>' : items.map((p) => {
    const activity = formatContactActivity(p.last_ping_at);
    const action = actionFor ? actionFor(p) : "";
    return `
                            <li class="shared-project-item" data-project-id="${p.id}">
                                <span class="shared-project-name">${escapeHtml(p.name || "Proyecto #" + p.id)}</span>
                                ${role ? `<span class="shared-project-role">${escapeHtml(role)}</span>` : ""}
                                <span class="shared-project-status${activity.active ? " active" : ""}">${escapeHtml(activity.text)}</span>
                                ${action}
                            </li>`;
  }).join("")}
            </ul>
        </div>`;
  const leaveAction = (p) => `<button class="btn btn-secondary btn-sm" data-action="leave-shared-project" data-project-id="${p.id}" data-contact-id="${escapeHtml(String(contact.id || ""))}" data-project-name="${escapeHtml(p.name || "")}" title="Desvincularse de este proyecto (el contacto se conserva)">Desvincularse</button>`;
  if (isServer) {
    const revokeHostedAction = (p) => `<button class="btn btn-danger btn-sm" data-action="revoke-hosted-project" data-project-id="${p.id}" data-contact-id="${escapeHtml(String(contact.id || ""))}" data-project-name="${escapeHtml(p.name || "")}" title="Quitar este proyecto del servidor">Quitar del servidor</button>`;
    return `<div class="contact-shared-projects">
            ${section("Proyectos de los que es propietario", theirs, "propietario", revokeHostedAction)}
            ${section("Proyectos a los que tiene acceso", mine, "colaborador")}
        </div>`;
  }
  return `<div class="contact-shared-projects">
        ${section("Propietario de (colaboro en ellos)", theirs, "propietario", leaveAction)}
        ${section("Colaborador en (sus proyectos)", mine, "colaborador")}
    </div>`;
}
function renderContactHub(contact, shared) {
  if (!contact) return "";
  const verifyBadge = contact.did ? contact.verified_at ? ' <span class="badge-verified">verificado</span>' : ' <span class="badge-pending">sin verificar</span>' : "";
  const didRow = contact.did ? `<div class="contact-hub-row"><span class="label">Identidad:</span> <code title="${escapeHtml(contact.did)}">${escapeHtml(shortContactDID(contact.did))}</code>${verifyBadge}</div>` : "";
  const serverRow = contact.server_url ? `<div class="contact-hub-row"><span class="label">Servidor:</span> <code title="${escapeHtml(contact.server_url)}">${escapeHtml(shortContactURL(contact.server_url))}</code></div>` : "";
  const tailcatRow = contact.tailcat_addr ? `<div class="contact-hub-row"><span class="label">Tailcat:</span> <code title="${escapeHtml(contact.tailcat_addr)}">${escapeHtml(shortContactURL(contact.tailcat_addr))}</code></div>` : "";
  const conn = contact.remote_user_id > 0 ? lastConnectionsCache.get(contact.remote_user_id) : void 0;
  let connRows = "";
  if (conn) {
    const origins = (conn.origin_projects || []).map((p) => escapeHtml(p.name));
    const targets = (conn.targets || []).map((p) => escapeHtml(p.name));
    if (origins.length) connRows += `<div class="contact-hub-row"><span class="label">Colabora en:</span> ${origins.join(", ")}</div>`;
    if (targets.length) connRows += `<div class="contact-hub-row"><span class="label">Invitable a:</span> ${targets.join(", ")}</div>`;
    if (conn.last_activity) connRows += `<div class="contact-hub-row"><span class="label">\xDAltima actividad:</span> ${escapeHtml(formatLastChecked(conn.last_activity))}</div>`;
  }
  const isServerContact2 = !!(contact && contact.kind === "server");
  let projectsHtml = "";
  if (shared && typeof shared === "object") {
    projectsHtml = renderSharedProjects(shared, contact);
  }
  const proyectosContent = [connRows, projectsHtml].filter(Boolean).join("");
  const redContent = [didRow, serverRow, tailcatRow].filter(Boolean).join("");
  const projectsTitle = isServerContact2 ? "Proyectos alojados" : "Proyectos en com\xFAn";
  let out = "";
  if (proyectosContent) {
    out += `<details style="margin-top:4px;"><summary style="cursor:pointer;font-weight:600;font-size:var(--fs-xs);color:var(--text);">${projectsTitle}</summary><div style="margin-top:2px;">${proyectosContent}</div></details>`;
  }
  if (redContent) {
    out += `<details style="margin-top:4px;"><summary style="cursor:pointer;font-weight:600;font-size:var(--fs-xs);color:var(--text);">Red y direcci\xF3n</summary><div style="margin-top:2px;">${redContent}</div></details>`;
  }
  return out;
}
function bindLeaveSharedProjectButtons(root, contactId) {
  root.querySelectorAll('[data-action="leave-shared-project"]').forEach((btn) => {
    btn.addEventListener("click", (e) => {
      leaveSharedProject(contactId, e.currentTarget);
    });
  });
  root.querySelectorAll('[data-action="revoke-hosted-project"]').forEach((btn) => {
    btn.addEventListener("click", async (e) => {
      e.stopPropagation();
      const projectId = parseInt(e.currentTarget.dataset.projectId, 10);
      const projectName = e.currentTarget.dataset.projectName || "este proyecto";
      if (isNaN(projectId)) return;
      if (!await ConfirmationModal.show(
        `Quitar \xAB${projectName}\xBB del servidor?`,
        { title: "Quitar del servidor", confirmText: "Quitar", variant: "danger" }
      )) return;
      document.dispatchEvent(new CustomEvent("espejo:revoke-from-server", { detail: { projectId } }));
    });
  });
}
async function leaveSharedProject(contactId, btn) {
  const ownerProjectId = parseInt(btn.dataset.projectId, 10);
  const projectName = btn.dataset.projectName || "este proyecto";
  if (isNaN(ownerProjectId)) return;
  if (!await ConfirmationModal.show(
    `Desvincularse de \xAB${projectName}\xBB? Dejar\xE1s de colaborar en este proyecto. El contacto se conserva.`,
    { title: "Desvincularse", confirmText: "Desvincularse", variant: "primary" }
  )) return;
  const contact = (lastContactsCache || []).find((c) => c.id === contactId);
  const contactTailcat = contact ? contact.tailcat_addr || "" : "";
  if (!contactTailcat) {
    showToast("Sin direcci\xF3n de contacto: nada se ha tocado", "warning");
    return;
  }
  let rows = [];
  try {
    const resp = await apiRaw("/api/remote-projects");
    if (resp.ok) rows = await resp.json().catch(() => []);
  } catch (e) {
  }
  const matches = (rows || []).filter((rp) => !rp.revoked_at && rp.project_id === ownerProjectId && rp.tailcat_addr === contactTailcat);
  if (matches.length === 0) {
    showToast("No se encontr\xF3 el proyecto remoto en esta instancia; nada se ha tocado", "warning");
    return;
  }
  if (matches.length > 1) {
    showToast("Varios proyectos coinciden; por seguridad, qu\xEDtalo desde Proyectos remotos", "warning");
    return;
  }
  await removeRemoteProject(matches[0].id);
  try {
    loadDashboardBridge();
  } catch (e) {
  }
}
async function loadContacts() {
  const listEl = document.getElementById("contacts-list");
  const countEl = document.getElementById("contacts-count");
  if (!listEl) return;
  try {
    const response = await apiRaw("/api/contacts");
    if (!response.ok) throw new Error("Failed to load contacts");
    const contacts = await response.json();
    setLastContactsCache(contacts || []);
    try {
      document.dispatchEvent(new CustomEvent("espejo:refresh-server-toggles"));
    } catch (e) {
    }
    if (countEl) countEl.textContent = contacts.length + " contacto" + (contacts.length !== 1 ? "s" : "");
    if (!contacts || contacts.length === 0) {
      listEl.innerHTML = renderEmptyState({ message: "No hay contactos todav\xEDa", hint: "Se crean autom\xE1ticamente al aceptar invitaciones o unirse a proyectos." });
      return;
    }
    let connByUser = /* @__PURE__ */ new Map();
    try {
      const connResp = await apiRaw("/api/projects/connections");
      if (connResp.ok) {
        const conns = await connResp.json().catch(() => []);
        (conns || []).forEach((cn) => {
          connByUser.set(cn.user_id, cn);
        });
      }
    } catch (e) {
    }
    setLastConnectionsCache(connByUser);
    listEl.innerHTML = contacts.map((c) => {
      const displayName = displayContactName(c);
      return `
                <div class="contact-card" data-contact-id="${c.id}">
                    <div class="contact-header">
                        <input type="text" class="contact-name-input" value="${escapeHtml(displayName)}" readonly data-original="${escapeHtml(displayName)}" />
                        <button class="btn btn-danger btn-sm contact-delete-btn" data-action="contact-delete-mutual" data-contact-id="${escapeHtml(String(c.id))}" title="Eliminar contacto mutuo">\u{1F5D1}</button>
                    </div>
                </div>
            `;
    }).join("");
    renderPendingSharesInConexiones(pendingSharesStore.state);
    renderPendingProjectShares(pendingSharesStore.state);
  } catch (e) {
    console.error("Load contacts error:", e);
    listEl.innerHTML = renderEmptyState({ message: "Error al cargar contactos", hint: "Puede ser un problema temporal de conexi\xF3n.", action: { variant: "outline", dataAction: "act_30", text: "Reintentar" } });
  }
}
function contactCardOf(btn) {
  return btn ? btn.closest(".contact-card, .connection-card") : null;
}
function setCardBtnHidden(card, sel, hidden) {
  if (!card) return;
  const el = card.querySelector(sel);
  if (el) el.classList.toggle("hidden", hidden);
}
function editContactName(contactId, btn) {
  const card = contactCardOf(btn);
  if (!card) return;
  const input = card.querySelector(".contact-name-input");
  const saveBtns = card.querySelector(".contact-save-btns");
  if (!input || !saveBtns) return;
  input.readOnly = false;
  input.focus();
  btn.classList.add("hidden");
  setCardBtnHidden(card, ".contact-alerts-btn", true);
  setCardBtnHidden(card, ".contact-delete-btn", true);
  saveBtns.classList.remove("hidden");
}
function cancelContactEdit(contactId, btn) {
  const card = contactCardOf(btn);
  if (!card) return;
  const input = card.querySelector(".contact-name-input");
  const saveBtns = card.querySelector(".contact-save-btns");
  const editBtn = card.querySelector(".contact-edit-btn");
  if (!input || !saveBtns || !editBtn) return;
  input.value = input.dataset.original;
  input.readOnly = true;
  saveBtns.classList.add("hidden");
  editBtn.classList.remove("hidden");
  setCardBtnHidden(card, ".contact-alerts-btn", false);
  setCardBtnHidden(card, ".contact-delete-btn", false);
}
async function saveContactName(contactId, btn) {
  const card = contactCardOf(btn);
  if (!card) return;
  const input = card.querySelector(".contact-name-input");
  if (!input) return;
  const newName = input.value.trim();
  if (!newName) {
    showToast("El nombre no puede estar vac\xEDo", "warning");
    return;
  }
  try {
    const response = await apiRaw(`/api/contacts/${contactId}/name`, {
      method: "PUT",
      body: JSON.stringify({ display_name: newName })
    });
    if (response.ok) {
      input.dataset.original = newName;
      input.readOnly = true;
      card.querySelector(".contact-save-btns").classList.add("hidden");
      setCardBtnHidden(card, ".contact-edit-btn", false);
      setCardBtnHidden(card, ".contact-alerts-btn", false);
      setCardBtnHidden(card, ".contact-delete-btn", false);
      showToast("Nombre actualizado", "success");
    } else {
      const err = await response.json();
      showToast(err.error || "Error al guardar", "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  }
}
function showAddContactDidModal() {
  const modal = document.getElementById("add-contact-did-modal");
  if (!modal) return;
  const didEl = document.getElementById("add-contact-did");
  const errEl = document.getElementById("add-contact-did-error");
  if (didEl) didEl.value = "";
  if (errEl) {
    errEl.textContent = "";
    errEl.classList.add("hidden");
  }
  const trigger = document.activeElement;
  if (trigger && trigger.id) modal.querySelector(".modal-content").dataset.triggerId = trigger.id;
  modal.classList.add("active");
  trapFocus(modal);
  if (didEl) didEl.focus();
}
async function submitAddContactDid() {
  const didEl = document.getElementById("add-contact-did");
  const errEl = document.getElementById("add-contact-did-error");
  const fail = (msg) => {
    if (errEl) {
      errEl.textContent = msg;
      errEl.classList.remove("hidden");
    }
    showToast(msg, "error");
  };
  let contacts = typeof lastContactsCache !== "undefined" && lastContactsCache || [];
  try {
    const fresh = await contactsApi.list();
    if (Array.isArray(fresh)) {
      setLastContactsCache(fresh);
      contacts = fresh;
    }
  } catch (e) {
  }
  let result2;
  try {
    const rawDid = didEl ? didEl.value : "";
    const linkData = parseContactLink(rawDid);
    const did = linkData ? linkData.did : rawDid;
    const displayName = linkData ? linkData.name || "" : "";
    result2 = await submitDidContact({
      did,
      displayName,
      existingContacts: contacts,
      createContact: (payload) => contactsApi.create(
        payload.remote_user_id,
        payload.display_name,
        linkData ? linkData.tailcat_addr : payload.tailcat_addr,
        payload.did,
        linkData ? linkData.server_url : "",
        linkData && linkData.tailcat_port ? parseInt(linkData.tailcat_port, 10) : 0
      ),
      inviteContact: async (created) => {
        if (created && created.id) {
          try {
            await loadContacts();
          } catch (e) {
          }
        }
        if (created && created.delivery === "deferred") {
          return {
            ok: false,
            delivered: false,
            message: "Contacto guardado. A\xFAn no hay una direcci\xF3n alcanzable: la solicitud se enviar\xE1 cuando el contacto aparezca en tu red; para otra red, a\xF1\xE1delo con su enlace de servidor (incluye URL y t\xFAnel)."
          };
        }
        return { ok: true, delivered: true };
      }
    });
  } catch (e) {
    const msg = e && e.data && e.data.error || "Error de conexi\xF3n";
    fail(msg);
    return;
  }
  if (result2.outcome === "invalid") {
    fail(result2.message);
    return;
  }
  closeModal("add-contact-did-modal");
  showToast(result2.message, result2.tone || "info");
  try {
    await loadContacts();
  } catch (e) {
  }
  if (serverMode) {
    try {
      loadServerDashboardBridge();
    } catch (e) {
    }
  }
}
async function deleteContact(contactId) {
  let shared = null;
  try {
    const resp = await apiRaw("/api/contacts/" + contactId + "/shared-projects");
    if (resp.ok) shared = await resp.json();
  } catch (e) {
  }
  const names = shared ? [...shared.my_projects_where_they_collaborate || [], ...shared.their_projects_where_i_collaborate || []].map((p) => escapeHtml(p.name)) : [];
  const affected = names.length ? ` Proyectos afectados: ${names.join(", ")}.` : "";
  const confirmed = await confirmDangerous({
    title: "Eliminar contacto",
    message: "\xBFQuieres eliminar este contacto de tu lista?",
    step2Title: "Confirmar eliminaci\xF3n",
    step2Message: `Eliminar este contacto cortar\xE1 la conexi\xF3n con TODOS los proyectos remotos compartidos con \xE9l.${affected}`,
    confirmLabel: "S\xED, eliminar",
    cancelLabel: "Cancelar"
  });
  if (!confirmed) return;
  try {
    const response = await apiRaw(`/api/contacts?id=${contactId}`, { method: "DELETE" });
    if (response.ok) {
      let msg = "Contacto eliminado";
      try {
        const body = await response.json();
        if (body && body.message) msg = body.message;
      } catch (e) {
      }
      showToast(msg, "success");
      await loadContacts();
    } else {
      showToast("Error al eliminar", "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  }
}
async function deleteContactMutual(contactId) {
  let contact = null;
  try {
    const contacts = (await apiRaw("/api/contacts/")).ok ? await (await apiRaw("/api/contacts/")).json() : [];
    contact = contacts.find((c) => c.id === contactId);
  } catch (e) {
  }
  const serverName = contact ? escapeHtml(contact.display_name || "este servidor") : "este contacto";
  const hasServerUrl = contact && contact.server_url;
  const confirmed = await ConfirmationModal.show(
    `Eliminar contacto en AMBOS lados? Se borrar\xE1n los proyectos sincronizados.${hasServerUrl ? " (Servidor: " + serverName + ")" : ""}`,
    { title: "Eliminar contacto mutuo", confirmText: "Eliminar", requireInput: "ELIMINAR" }
  );
  if (!confirmed) return;
  try {
    const response = await apiRaw("/api/contacts?id=" + contactId, { method: "DELETE" });
    if (response.ok) {
      let msg = "Contacto y proyectos sincronizados eliminados";
      try {
        const body = await response.json();
        if (body && body.message) msg = body.message;
      } catch (e) {
      }
      showToast(msg, "success");
      await loadContacts();
      loadDashboardBridge();
      loadServerDashboardBridge();
    } else {
      showToast("Error al eliminar", "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  }
}

// web/static/features/files/files.js
function setupFileExplorer() {
}
function getTabEl(suffix) {
  if (activeTabId && activeTabId.startsWith("project-")) {
    if (suffix === "file-breadcrumb") {
      return document.getElementById(`pd-breadcrumb-${activeTabId}`);
    }
    return document.getElementById(`pd-${suffix}-${activeTabId}`);
  }
  return document.getElementById(suffix === "file-list" ? "file-list" : suffix === "file-breadcrumb" ? "file-breadcrumb" : suffix);
}
function filesNavigateTo(path) {
  setFilesCurrentPath(path);
  if (activeTabId && tabStates[activeTabId]) {
    tabStates[activeTabId].filesCurrentPath = path;
    tabStates[activeTabId].selectedFiles = /* @__PURE__ */ new Set();
    filesResetBulkSearch(activeTabId);
  }
  filesLoadDir();
}
function filesLoadDir() {
  const tbody = getTabEl("file-list");
  if (!tbody || !currentProject) return;
  tbody.innerHTML = renderSkeletonTable(5, 6);
  apiRaw(`/api/files?action=list&project_id=${currentProject.id}&path=${encodeURIComponent(filesCurrentPath)}`).then((r) => r.json()).then((files) => {
    if (!files || files.length === 0) {
      tbody.innerHTML = renderEmptyState({ message: "Carpeta vac\xEDa", colspan: 6 });
      return;
    }
    files.sort((a, b) => {
      if (a.is_dir !== b.is_dir) return a.is_dir ? -1 : 1;
      return a.name.localeCompare(b.name);
    });
    if (!tabStates[activeTabId]) tabStates[activeTabId] = { currentProject: null, filesCurrentPath: "/" };
    if (!tabStates[activeTabId].selectedFiles) tabStates[activeTabId].selectedFiles = /* @__PURE__ */ new Set();
    const selectedFiles = tabStates[activeTabId].selectedFiles;
    tbody.innerHTML = files.map((f) => {
      const icon = f.is_dir ? "\u{1F4C1}" : getFileIcon(f.name);
      const dblclick = f.is_dir ? ' data-file-dir="1"' : "";
      const date = new Date(f.modified).toLocaleDateString("es-ES", { day: "2-digit", month: "short", year: "numeric" });
      const isSelected = selectedFiles.has(f.path);
      return `<tr ${dblclick} data-file-path="${escapeHtml(f.path)}">
                    <td><input type="checkbox" class="file-row-checkbox" ${isSelected ? "checked" : ""} data-action="files-toggle-row" data-path="${escapeHtml(f.path)}"></td>
                    <td><span class="file-name"><span class="file-icon">${icon}</span>${escapeHtml(f.name)}</span></td>
                    <td>${(() => {
        const kind = f.persistent_kind === "project_file" ? "Proyecto" : f.persistent_kind ? "Persistente" : "";
        return kind ? `${getFileType(f)} \xB7 ${kind}` : getFileType(f);
      })()}</td>
                    <!-- F-UAT-04 (owner 2026-10-12): a marked file keeps its
                         media type \u2014 the kind reads as a suffix ("V\xEDdeo \xB7
                         Persistente") instead of eating it; unmarked files
                         keep the extension label (never blank \u2014 getFileType
                         falls back to "Archivo"). -->
                    <td>${f.is_dir ? "-" : formatBytes(f.size)}</td>
                    <td class="file-date">${date}</td>
                    <td>
                        ${!f.is_dir ? `<button class="btn btn-secondary btn-sm" data-action="files-download" data-path="${escapeHtml(f.path)}" data-name="${escapeHtml(f.name)}">Bajar</button>` : ""}
                        <button class="btn btn-danger btn-sm" data-action="files-delete" data-path="${escapeHtml(f.path)}" data-name="${escapeHtml(f.name)}">X</button>
                    </td>
                </tr>`;
    }).join("");
    filesUpdateBulkBar();
  }).catch((e) => {
    console.error("filesLoadDir error:", e);
    tbody.innerHTML = renderEmptyState({ message: "Error al cargar: " + (e.message || e), action: { variant: "outline", dataAction: "files-retry", text: "Reintentar" }, colspan: 6 });
  });
  filesUpdateBreadcrumb();
}
function getFileIcon(name) {
  const ext = name.split(".").pop().toLowerCase();
  const icons = {
    pdf: "\u{1F4C4}",
    doc: "\u{1F4DD}",
    docx: "\u{1F4DD}",
    txt: "\u{1F4DD}",
    xls: "\u{1F4CA}",
    xlsx: "\u{1F4CA}",
    csv: "\u{1F4CA}",
    jpg: "\u{1F5BC}",
    jpeg: "\u{1F5BC}",
    png: "\u{1F5BC}",
    gif: "\u{1F5BC}",
    svg: "\u{1F5BC}",
    mp4: "\u{1F3AC}",
    mov: "\u{1F3AC}",
    avi: "\u{1F3AC}",
    mp3: "\u{1F3B5}",
    wav: "\u{1F3B5}",
    zip: "\u{1F4E6}",
    rar: "\u{1F4E6}",
    psd: "\u{1F3A8}",
    ai: "\u{1F3A8}",
    prproj: "\u{1F3A8}"
  };
  return icons[ext] || "\u{1F4C4}";
}
var FILE_TYPE_MAP = {
  // Documentos
  txt: "Documento",
  md: "Documento",
  rtf: "Documento",
  tex: "Documento",
  pdf: "PDF",
  doc: "Documento",
  docx: "Documento",
  odt: "Documento",
  // Hojas de cálculo
  xls: "Hoja de c\xE1lculo",
  xlsx: "Hoja de c\xE1lculo",
  ods: "Hoja de c\xE1lculo",
  csv: "Hoja de c\xE1lculo",
  // Imágenes
  jpg: "Imagen",
  jpeg: "Imagen",
  png: "Imagen",
  gif: "Imagen",
  svg: "Imagen",
  webp: "Imagen",
  bmp: "Imagen",
  tiff: "Imagen",
  ico: "Imagen",
  // Vídeo
  mp4: "V\xEDdeo",
  mov: "V\xEDdeo",
  avi: "V\xEDdeo",
  mkv: "V\xEDdeo",
  webm: "V\xEDdeo",
  flv: "V\xEDdeo",
  wmv: "V\xEDdeo",
  // Audio
  mp3: "Audio",
  wav: "Audio",
  flac: "Audio",
  ogg: "Audio",
  m4a: "Audio",
  aac: "Audio",
  // Código
  js: "C\xF3digo",
  ts: "C\xF3digo",
  jsx: "C\xF3digo",
  tsx: "C\xF3digo",
  py: "C\xF3digo",
  rb: "C\xF3digo",
  php: "C\xF3digo",
  java: "C\xF3digo",
  cpp: "C\xF3digo",
  c: "C\xF3digo",
  h: "C\xF3digo",
  hpp: "C\xF3digo",
  cs: "C\xF3digo",
  go: "C\xF3digo",
  rs: "C\xF3digo",
  swift: "C\xF3digo",
  kt: "C\xF3digo",
  html: "C\xF3digo",
  htm: "C\xF3digo",
  css: "C\xF3digo",
  scss: "C\xF3digo",
  sass: "C\xF3digo",
  less: "C\xF3digo",
  json: "C\xF3digo",
  xml: "C\xF3digo",
  yaml: "C\xF3digo",
  yml: "C\xF3digo",
  toml: "C\xF3digo",
  sql: "C\xF3digo",
  sh: "C\xF3digo",
  bat: "C\xF3digo",
  ps1: "C\xF3digo",
  // Archivos comprimidos
  zip: "Archivo",
  rar: "Archivo",
  "7z": "Archivo",
  tar: "Archivo",
  gz: "Archivo",
  bz2: "Archivo",
  xz: "Archivo",
  // Otros
  psd: "Dise\xF1o",
  ai: "Dise\xF1o",
  fig: "Dise\xF1o",
  sketch: "Dise\xF1o",
  xd: "Dise\xF1o",
  prproj: "Proyecto",
  aep: "Proyecto",
  fcp: "Proyecto",
  exe: "Ejecutable",
  dll: "Ejecutable",
  so: "Ejecutable",
  dylib: "Ejecutable",
  app: "Ejecutable",
  apk: "Ejecutable",
  ipa: "Ejecutable",
  db: "Base de datos",
  sqlite: "Base de datos",
  sqlitedb: "Base de datos",
  log: "Log",
  font: "Fuente",
  ttf: "Fuente",
  otf: "Fuente",
  woff: "Fuente",
  woff2: "Fuente"
};
function getFileType(file) {
  if (file.is_dir) return "Carpeta";
  const ext = (file.name.split(".").pop() || "").toLowerCase();
  return FILE_TYPE_MAP[ext] || "Archivo";
}
function filesUpdateBreadcrumb() {
  const container = getTabEl("file-breadcrumb");
  if (!container) return;
  const parts = filesCurrentPath.split("/").filter(Boolean);
  let html = '<button class="btn btn-secondary btn-sm" data-action="files-nav" data-path="/" style="padding:2px 6px;" title="Ra\xEDz">\u{1F3E0}</button>';
  let cumulative = "";
  for (const part of parts) {
    cumulative += "/" + part;
    const p = cumulative;
    html += '<span class="breadcrumb-sep" style="margin:0 2px;">&rsaquo;</span>';
    html += `<button class="btn btn-secondary btn-sm" data-action="files-nav" data-path="${escapeHtml(p)}" style="padding:2px 6px;">${escapeHtml(part)}</button>`;
  }
  if (filesCurrentPath !== "/") {
    const parentPath = filesCurrentPath.substring(0, filesCurrentPath.lastIndexOf("/")) || "/";
    html = `<button class="btn btn-secondary btn-sm breadcrumb-up" data-action="files-nav" data-path="${escapeHtml(parentPath)}" title="Subir a carpeta padre" aria-label="Subir">\u2191 Subir</button>` + html;
  }
  container.innerHTML = html;
}
function filesGetSelectedPaths() {
  if (!activeTabId || !tabStates[activeTabId] || !tabStates[activeTabId].selectedFiles) return [];
  return Array.from(tabStates[activeTabId].selectedFiles);
}
function filesUpdateBulkBar() {
  if (!activeTabId) return;
  const bulkBar = document.getElementById(`pd-bulk-bar-${activeTabId}`);
  const countEl = document.getElementById(`pd-bulk-count-${activeTabId}`);
  const checkAll = document.getElementById(`pd-check-all-${activeTabId}`);
  if (!bulkBar || !countEl || !checkAll) return;
  const selected = filesGetSelectedPaths();
  const count = selected.length;
  if (count > 0) {
    bulkBar.classList.remove("hidden");
    countEl.textContent = `${count} seleccionado${count !== 1 ? "s" : ""}`;
  } else {
    bulkBar.classList.add("hidden");
    countEl.textContent = "0 seleccionados";
    filesResetBulkSearch(activeTabId);
  }
  filesApplyBulkSearch();
  const tbody = getTabEl("file-list");
  const checkboxes = tbody ? tbody.querySelectorAll(".file-row-checkbox") : [];
  const visibleCheckboxes = Array.from(checkboxes).filter((cb) => !cb.disabled);
  checkAll.checked = visibleCheckboxes.length > 0 && visibleCheckboxes.every((cb) => cb.checked);
  checkAll.indeterminate = visibleCheckboxes.length > 0 && !checkAll.checked && Array.from(checkboxes).some((cb) => cb.checked);
}
function filesApplyBulkSearch() {
  if (!activeTabId) return { matched: 0, total: 0 };
  const state = tabStates[activeTabId] || {};
  const query = (state.bulkSearch || "").trim().toLowerCase();
  const selected = new Set(filesGetSelectedPaths());
  const tbody = getTabEl("file-list");
  const rows = tbody ? tbody.querySelectorAll("tr[data-file-path]") : [];
  let matched = 0;
  rows.forEach((row) => {
    if (!query) {
      row.classList.remove("u-js-hidden");
      row.style.display = "";
      return;
    }
    const path = row.dataset.filePath;
    const name = path.split("/").pop() || path;
    const hit = selected.has(path) && name.toLowerCase().includes(query);
    if (hit) matched++;
    row.style.display = hit ? "" : "none";
  });
  const counter = document.getElementById(`pd-bulk-search-count-${activeTabId}`);
  if (counter) {
    const total = selected.size;
    counter.textContent = query ? `${matched} de ${total} archivo${total !== 1 ? "s" : ""} coincide${matched !== 1 ? "n" : ""}` : "";
  }
  return { matched, total: selected.size };
}
function filesBulkSearch(tabId, value) {
  if (!tabStates[tabId]) return;
  const state = tabStates[tabId];
  const query = value || "";
  if (query.trim() && !state.bulkSearchSnapshot) {
    state.bulkSearchSnapshot = Array.from(state.selectedFiles || []);
  }
  state.bulkSearch = query;
  filesUpdateBulkBar();
}
function filesBulkSearchKey(event, tabId) {
  if (event.key !== "Escape") return;
  event.preventDefault();
  filesBulkSearchClose(tabId);
}
function filesBulkSearchClose(tabId) {
  if (!tabStates[tabId]) return;
  const state = tabStates[tabId];
  const input = document.getElementById(`pd-bulk-search-${tabId}`);
  if (input) {
    input.value = "";
    input.blur();
  }
  state.bulkSearch = "";
  if (state.bulkSearchSnapshot) {
    const tbody = getTabEl("file-list");
    const present = new Set(tbody ? Array.from(tbody.querySelectorAll("tr[data-file-path]")).map((r) => r.dataset.filePath) : []);
    state.selectedFiles = new Set(state.bulkSearchSnapshot.filter((p) => present.has(p)));
    state.bulkSearchSnapshot = null;
    filesSyncSelectionUI();
  }
  filesUpdateBulkBar();
}
function filesResetBulkSearch(tabId) {
  if (!tabStates[tabId]) return;
  const state = tabStates[tabId];
  if (!state.bulkSearch && !state.bulkSearchSnapshot) return;
  state.bulkSearch = "";
  state.bulkSearchSnapshot = null;
  const input = document.getElementById(`pd-bulk-search-${tabId}`);
  if (input) input.value = "";
}
function filesSyncSelectionUI() {
  const tbody = getTabEl("file-list");
  if (!tbody) return;
  const selected = new Set(filesGetSelectedPaths());
  tbody.querySelectorAll("tr[data-file-path]").forEach((row) => {
    const checkbox = row.querySelector(".file-row-checkbox");
    const isSelected = selected.has(row.dataset.filePath);
    if (checkbox) checkbox.checked = isSelected;
    row.classList.toggle("selected", isSelected);
  });
}
function filesToggleRow(tabId, path, checkbox) {
  if (!tabStates[tabId]) tabStates[tabId] = { currentProject: null, filesCurrentPath: "/" };
  if (!tabStates[tabId].selectedFiles) tabStates[tabId].selectedFiles = /* @__PURE__ */ new Set();
  const selectedFiles = tabStates[tabId].selectedFiles;
  if (checkbox.checked) {
    selectedFiles.add(path);
  } else {
    selectedFiles.delete(path);
  }
  const row = checkbox.closest("tr");
  if (row) row.classList.toggle("selected", checkbox.checked);
  filesUpdateBulkBar();
}
function filesToggleSelectAll(tabId) {
  if (!tabStates[tabId]) tabStates[tabId] = { currentProject: null, filesCurrentPath: "/" };
  if (!tabStates[tabId].selectedFiles) tabStates[tabId].selectedFiles = /* @__PURE__ */ new Set();
  const selectedFiles = tabStates[tabId].selectedFiles;
  const checkAll = document.getElementById(`pd-check-all-${tabId}`);
  if (!checkAll) return;
  const tbody = getTabEl("file-list");
  const checkboxes = tbody ? tbody.querySelectorAll(".file-row-checkbox") : [];
  checkboxes.forEach((cb) => {
    const row = cb.closest("tr");
    const path = row ? row.dataset.filePath : null;
    if (path) {
      cb.checked = checkAll.checked;
      if (checkAll.checked) {
        selectedFiles.add(path);
      } else {
        selectedFiles.delete(path);
      }
      if (row) row.classList.toggle("selected", checkAll.checked);
    }
  });
  filesUpdateBulkBar();
}
function filesClearSelection() {
  if (!activeTabId || !tabStates[activeTabId]) return;
  tabStates[activeTabId].selectedFiles = /* @__PURE__ */ new Set();
  filesResetBulkSearch(activeTabId);
  const checkAll = document.getElementById(`pd-check-all-${activeTabId}`);
  if (checkAll) checkAll.checked = false;
  filesSyncSelectionUI();
  filesUpdateBulkBar();
}
async function filesBulkAction(tabId, action) {
  const paths = filesGetSelectedPaths();
  if (paths.length === 0) {
    showToast("No hay archivos seleccionados", "warning");
    return;
  }
  const actionLabels = {
    delete: "Eliminar",
    persistent: "Marcar como persistente",
    project_file: "Marcar como archivo de proyecto"
  };
  const actionLabel = actionLabels[action] || action;
  const projectId = currentProject.id;
  const displayPaths = paths.slice(0, 5);
  const moreCount = paths.length - 5;
  let message = `\xBF${actionLabel} ${paths.length} elemento${paths.length !== 1 ? "s" : ""}?

`;
  message += displayPaths.map((p) => `\u2022 ${p}`).join("\n");
  if (moreCount > 0) {
    message += `
\u2022 ... y ${moreCount} m\xE1s`;
  }
  let confirmed = false;
  if (action === "delete") {
    confirmed = await ConfirmationModal.show(message, {
      title: "Confirmar eliminaci\xF3n en lote",
      confirmText: "Eliminar",
      cancelText: "Cancelar",
      variant: "danger",
      requireInput: "ELIMINAR",
      inputPlaceholder: "Escribe ELIMINAR para confirmar"
    });
  } else {
    confirmed = await ConfirmationModal.show(message, {
      title: `Confirmar ${actionLabel.toLowerCase()} en lote`,
      confirmText: actionLabel,
      cancelText: "Cancelar",
      variant: action === "persistent" ? "primary" : "secondary"
    });
  }
  if (!confirmed) return;
  try {
    const resp = await apiRaw(`/api/files/bulk?project_id=${projectId}&action=bulk`, {
      method: "POST",
      body: JSON.stringify({ project_id: projectId, paths, action })
    });
    const result2 = await resp.json();
    if (!resp.ok) {
      showToast(result2.error || "Error en acci\xF3n en lote", "error");
      return;
    }
    const succeeded = result2.succeeded || [];
    const failed = result2.failed || [];
    if (succeeded.length > 0) {
      showToast(`${succeeded.length} elemento${succeeded.length !== 1 ? "s" : ""} ${action === "delete" ? "eliminado" : "actualizado"}${succeeded.length !== 1 ? "s" : ""} correctamente`, "success");
    }
    if (failed.length > 0) {
      const reasons = failed.map((f) => `${f.path}: ${f.reason}`).join("; ");
      showToast(`${failed.length} fallaron: ${reasons}`, "error");
    }
    filesClearSelection();
    filesLoadDir();
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  }
}
var BULK_EDIT_KINDS = {
  persistent: {
    label: "persistente",
    action: "Convertir a persistente",
    hint: "Un archivo persistente no se borra por error y se sincroniza siempre con el resto del proyecto."
  },
  project_file: {
    label: "archivo de proyecto",
    action: "Marcar como archivo de proyecto",
    hint: "El archivo queda etiquetado como material del proyecto, visible para el resto de miembros."
  }
};
var BULK_FAILURE_REASONS = {
  "not found": "no encontrado",
  "access denied": "sin permiso",
  "failed to mark": "no se pudo marcar",
  "failed to delete": "no se pudo eliminar",
  "internal error": "error interno"
};
function filesBulkFailureText(reason) {
  if (!reason) return "error desconocido";
  return BULK_FAILURE_REASONS[reason] || reason;
}
function showBulkEditModal(tabId) {
  if (!currentProject) return;
  const targetTabId = tabId || activeTabId;
  const selected = filesGetSelectedPaths();
  if (selected.length === 0) {
    showToast("No hay archivos seleccionados", "warning");
    return;
  }
  const state = tabStates[targetTabId] || {};
  const query = (state.bulkSearch || "").trim().toLowerCase();
  const candidates = query ? selected.filter((p) => (p.split("/").pop() || p).toLowerCase().includes(query)) : selected;
  if (candidates.length === 0) {
    showToast("Ning\xFAn archivo seleccionado coincide con la b\xFAsqueda", "warning");
    return;
  }
  const summary = document.getElementById("bulk-edit-summary");
  if (summary) {
    summary.textContent = query ? `${candidates.length} de ${selected.length} archivo${selected.length !== 1 ? "s" : ""} seleccionado${selected.length !== 1 ? "s" : ""} coincide${candidates.length !== 1 ? "n" : ""} con la b\xFAsqueda` : `${selected.length} archivo${selected.length !== 1 ? "s" : ""} seleccionado${selected.length !== 1 ? "s" : ""}`;
  }
  const list = document.getElementById("bulk-edit-list");
  if (list) {
    list.innerHTML = candidates.map((p) => {
      const name = p.split("/").pop() || p;
      const attrPath = escapeHtml(p);
      return `<label style="display:flex;align-items:center;gap:var(--space-2);cursor:pointer;">
                <input type="checkbox" class="bulk-edit-file" value="${attrPath}" checked style="width:auto;">
                <span>${escapeHtml(name)}</span>
                <span class="text-secondary text-xs">${escapeHtml(p)}</span>
            </label>`;
    }).join("");
  }
  const kindSelect = document.getElementById("bulk-edit-kind");
  if (kindSelect) kindSelect.value = "persistent";
  filesBulkEditKindChanged();
  const modal = document.getElementById("bulk-edit-modal");
  if (!modal) return;
  modal.dataset.tabId = targetTabId;
  const trigger = document.activeElement;
  if (trigger && trigger.id) modal.querySelector(".modal-content").dataset.triggerId = trigger.id;
  modal.classList.add("active");
  trapFocus(modal);
}
function filesBulkEditKindChanged() {
  const kindSelect = document.getElementById("bulk-edit-kind");
  if (!kindSelect) return;
  const kind = BULK_EDIT_KINDS[kindSelect.value] || BULK_EDIT_KINDS.persistent;
  const submit = document.getElementById("bulk-edit-submit");
  if (submit) submit.textContent = kind.action;
  const hint = document.getElementById("bulk-edit-kind-hint");
  if (hint) hint.textContent = kind.hint;
}
async function submitBulkEdit() {
  const modal = document.getElementById("bulk-edit-modal");
  const list = document.getElementById("bulk-edit-list");
  const kindSelect = document.getElementById("bulk-edit-kind");
  if (!modal || !list || !kindSelect || !currentProject) return;
  const checked = Array.from(list.querySelectorAll(".bulk-edit-file:checked")).map((cb) => cb.value);
  if (checked.length === 0) {
    showToast("Selecciona al menos un archivo", "warning");
    return;
  }
  const kind = BULK_EDIT_KINDS[kindSelect.value] ? kindSelect.value : "persistent";
  const submitBtn = document.getElementById("bulk-edit-submit");
  if (submitBtn) submitBtn.disabled = true;
  try {
    const resp = await apiRaw(`/api/files/bulk?project_id=${currentProject.id}&action=bulk`, {
      method: "POST",
      body: JSON.stringify({ action: "edit", kind, paths: checked })
    });
    const result2 = await resp.json();
    if (!resp.ok) {
      showToast(result2.error || "Error al editar los archivos", "error");
      return;
    }
    const succeeded = result2.succeeded || [];
    const failed = result2.failed || [];
    if (succeeded.length > 0) {
      const n = succeeded.length;
      showToast(`${n} archivo${n !== 1 ? "s" : ""} marcado${n !== 1 ? "s" : ""} como ${BULK_EDIT_KINDS[kind].label}`, "success");
    }
    if (failed.length > 0) {
      const MAX_SHOWN = 3;
      const shown = failed.slice(0, MAX_SHOWN).map((f) => `${f.path}: ${filesBulkFailureText(f.reason)} \u2014 omitido`).join("; ");
      const rest = failed.length > MAX_SHOWN ? `; y ${failed.length - MAX_SHOWN} m\xE1s` : "";
      showToast(`${failed.length} sin editar: ${shown}${rest}`, "error");
    }
    closeModal("bulk-edit-modal");
    filesClearSelection();
    filesLoadDir();
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  } finally {
    if (submitBtn) submitBtn.disabled = false;
  }
}
function filesUpload() {
  const input = getTabEl("file-input");
  if (input) input.click();
}
function registerManualTransfer(id, phase, name) {
  document.dispatchEvent(new CustomEvent("espejo:manual-transfer", { detail: { type: "register", id, phase, name } }));
}
function updateManualTransferProgress(id, bytes, total) {
  document.dispatchEvent(new CustomEvent("espejo:manual-transfer", { detail: { type: "progress", id, bytes, total } }));
}
function filesHandleUpload(fileList) {
  if (!currentProject) return;
  const formData = new FormData();
  formData.append("path", filesCurrentPath);
  for (let i = 0; i < fileList.length; i++) formData.append("files", fileList[i]);
  const xhr = new XMLHttpRequest();
  xhr.open("POST", `/api/files?action=upload&project_id=${currentProject.id}`);
  showToast("Subiendo archivo(s)...", "info", "Transferencia", 3e4);
  registerManualTransfer(currentProject.id, "push", currentProject.name || "Proyecto " + currentProject.id);
  xhr.upload.onprogress = (ev) => {
    if (ev.lengthComputable) updateManualTransferProgress(currentProject.id, ev.loaded, ev.total);
  };
  xhr.onload = () => {
    if (xhr.status === 200) {
      showToast("Archivo(s) subido(s)", "success");
      document.dispatchEvent(new CustomEvent("espejo:manual-transfer", { detail: { type: "finish", id: currentProject.id, status: "completado" } }));
      filesLoadDir();
      return;
    }
    let msg = "Error al subir";
    try {
      const data = JSON.parse(xhr.responseText || "");
      if (data && data.error) msg = String(data.error);
    } catch (_) {
    }
    showToast(msg, "error");
    document.dispatchEvent(new CustomEvent("espejo:manual-transfer", { detail: { type: "finish", id: currentProject.id, status: "fallido" } }));
  };
  xhr.onerror = () => {
    showToast("Error de conexi\xF3n al subir", "error");
    document.dispatchEvent(new CustomEvent("espejo:manual-transfer", { detail: { type: "finish", id: currentProject.id, status: "fallido" } }));
  };
  xhr.send(formData);
}
function filesMkdir() {
  if (!currentProject) return;
  PromptModal.show("Nombre de la nueva carpeta:", { placeholder: "Nueva carpeta" }).then((name) => {
    if (!name) return;
    apiRaw(`/api/files?action=mkdir&project_id=${currentProject.id}`, {
      method: "POST",
      body: JSON.stringify({ path: filesCurrentPath, name })
    }).then((r) => r.json()).then(() => filesLoadDir()).catch(() => showToast("Error al crear carpeta", "error"));
  });
}
async function filesDelete(path, name) {
  if (!currentProject) return;
  if (!await ConfirmationModal.show('Eliminar "' + name + '"?')) return;
  apiRaw(`/api/files?action=delete&project_id=${currentProject.id}&path=${encodeURIComponent(path)}`, { method: "DELETE" }).then((r) => r.json()).then(() => filesLoadDir()).catch(() => showToast("Error al eliminar", "error"));
}
function filesDownload(path, name) {
  if (!currentProject) return;
  fetch(`/api/files?action=download&project_id=${currentProject.id}&path=${encodeURIComponent(path)}`, {
    credentials: "same-origin"
  }).then((r) => r.blob()).then((blob) => {
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = name;
    a.click();
    URL.revokeObjectURL(url);
  });
}

// web/static/features/network/lan-fusion.js
function contactLanHost(contact) {
  const url = contact && contact.server_url || "";
  if (!url) return "";
  try {
    return (new URL(url).hostname || "").trim();
  } catch (e) {
    return "";
  }
}
function lanPeerFusesIntoContact(peer, contact) {
  if (!peer || !contact) return false;
  const peerDid = ((peer.did || "") + "").trim();
  const contactDid = ((contact.did || "") + "").trim();
  if (peerDid && contactDid) return peerDid === contactDid;
  const peerIp = ((peer.ip || "") + "").trim();
  if (!peerIp) return false;
  const host = contactLanHost(contact);
  return !!host && peerIp === host;
}

// web/static/features/users/card-invite.js
function resolveCardInvitePeer(contact, peers) {
  if (!contact) return null;
  const did = ((contact.did || "") + "").trim();
  if (!Array.isArray(peers)) return null;
  if (did) {
    const byDid = peers.find(
      (p) => p && p.ip && p.port && ((p.did || "") + "").trim() === did
    );
    if (byDid) {
      const port = Number(byDid.port);
      if (Number.isInteger(port) && port > 0 && port <= 65535) {
        return { ip: byDid.ip, port };
      }
    }
  }
  for (const p of peers) {
    if (!p || !p.ip || !p.port) continue;
    if (lanPeerFusesIntoContact(p, contact)) {
      const port = Number(p.port);
      if (Number.isInteger(port) && port > 0 && port <= 65535) {
        return { ip: p.ip, port };
      }
    }
  }
  return null;
}
function buildCardInviteBody(args) {
  const body = {
    project_id: args.projectId,
    user_id: args.userId,
    folder_path: args.folder,
    access: args.access,
    joiner_did: args.joinerDid || "",
    card_invite: true
  };
  if (args.peer && args.peer.ip && args.peer.port) {
    body.peer_ip = args.peer.ip;
    body.peer_port = args.peer.port;
  }
  if (args.tailcatAddr) {
    body.peer_tailcat_addr = args.tailcatAddr;
  }
  if (args.serverUrl) {
    body.peer_server_url = args.serverUrl;
  }
  return body;
}
function cardInviteFeedback(args) {
  const data = args && args.data || {};
  if (!args.ok) {
    const err = typeof data.error === "string" && data.error ? data.error : String(args.status || "");
    return { kind: "error", text: "Error al invitar: " + err, showLink: false };
  }
  if (data.delivered === false) {
    const msg = typeof data.message === "string" && data.message ? data.message : "Tu contacto no est\xE1 despierto, pero podr\xE1 acceder a tu proyecto cuando se despierte con este enlace.";
    return { kind: "warning", text: msg, showLink: typeof data.token === "string" && !!data.token };
  }
  if (args.sentPeer) {
    if (data.delivered === true) {
      const msg2 = typeof data.message === "string" && data.message ? data.message : "Invitaci\xF3n enviada al contacto";
      return { kind: "success", text: msg2, showLink: false };
    }
    const msg = typeof data.message === "string" && data.message ? data.message : "Tu contacto no est\xE1 despierto, pero podr\xE1 acceder a tu proyecto cuando se despierte con este enlace.";
    return { kind: "warning", text: msg, showLink: typeof data.token === "string" && !!data.token };
  }
  return { kind: "success", text: "Miembro a\xF1adido al proyecto", showLink: false };
}
function buildLanCardAction(contact, lanPeer) {
  const hasLan = !!lanPeer;
  const title = hasLan ? "Invitar o compartir un proyecto con este contacto en la red local" : "Invitar a esta persona a un proyecto (elegir\xE1s el proyecto despu\xE9s)";
  return `<button class="btn btn-primary btn-sm dash-icon-btn" data-action="invite-general" data-contact-id="${contact.id}" title="${title}" aria-label="${title}">\u2709</button>`;
}

// web/static/features/projects/projects-dashboard.js
async function cancelParkingEntry(id, source) {
  return cancelParkingEntry2(id, source);
}
async function refreshPendingState2() {
  return refreshPendingState();
}
async function loadRemoteProjects() {
  try {
    const response = await apiRaw("/api/remote-projects");
    if (!response.ok) return;
    const remoteProjects = await response.json();
    setTransferProjectsCache(Array.isArray(remoteProjects) ? remoteProjects : []);
    renderConnectionBlocks2(remoteProjects);
    renderTransferPanelState(transferStore.state);
  } catch (e) {
    console.error("Remote projects error:", e);
  }
}
function renderInviteLinkModal2(invite) {
  return renderInviteLinkModal(invite, { trapFocus });
}
function loadServerDashboard2() {
  document.dispatchEvent(new CustomEvent("espejo:load-server-dashboard"));
  return Promise.resolve();
}
function renderConnectionBlocks2(remoteProjects) {
  document.dispatchEvent(new CustomEvent("espejo:render-connection-blocks", { detail: { remoteProjects: remoteProjects || [] } }));
}
function dispatchOpenChanges(projectId, explicitRole, globalProjectId) {
  const project = currentProject && currentProject.id === projectId ? currentProject : null;
  const role = explicitRole || (isOwnedByMe(project) ? "owner" : "collaborator");
  const gid = globalProjectId || project && project.global_id || void 0;
  document.dispatchEvent(new CustomEvent("espejo:open-changes", { detail: { projectId, role, globalProjectId: gid } }));
}
function dispatchCrownTransfer(projectId) {
  if (!currentProject || currentProject.id !== projectId) return;
  if (!currentUser || currentProject.owner_id !== currentUser.id) {
    showToast("Solo el propietario puede transferir la corona", "warning");
    return;
  }
  dispatchOpenChanges(projectId, "owner");
  document.dispatchEvent(new CustomEvent("espejo:crown-transfer", { detail: { projectId } }));
}
var revokeTarget = null;
var pingStatusPollInterval = null;
var lastKnownPingAt = null;
var originalDocumentTitle = document.title;
var MATRIX_ACTION_CAPABILITIES = {
  exclude: "can_exclude",
  host: "can_host",
  rules: "can_manage_rules"
};
var CONTACT_EXTRA_KEY = "espejosync_contact_extra_open_";
var browsePickerState2 = {};
var _inviteKnownDid = "";
var _invitePeer = null;
var _inviteServerUrl = "";
var _inviteTailcatAddr = "";
var pendingGeneralInvite = null;
var outgoingContactInvites = /* @__PURE__ */ new Set();
function hubCapacityReason(info) {
  if (!info || typeof info !== "object") return "";
  if (info.capacity && typeof info.capacity.message === "string" && info.capacity.message.trim()) {
    return info.capacity.message.trim();
  }
  if (typeof info.message === "string" && info.message.trim()) return info.message.trim();
  return "";
}
async function hubAdmissionCapabilities(projectId) {
  try {
    const resp = await apiRaw(`/api/sync/decision-matrix?project_id=${projectId}&role=owner`);
    if (resp && resp.ok) {
      const data = await resp.json();
      const capabilities = data && data.capabilities ? { ...data.capabilities } : {};
      if (data && data.project_id != null) capabilities.project_id = data.project_id;
      if (data && data.role) capabilities.role = data.role;
      if (data && data.capacity && data.capacity.message) capabilities.message = data.capacity.message;
      return capabilities;
    }
  } catch (e) {
  }
  return {};
}
function isOwnedByMe(project) {
  if (!project || !currentUser) return false;
  const owner = project.owner_id;
  const mine = currentUser.id;
  return owner != null && mine != null && owner === mine;
}
function isOwnRegisterRemoteProject(rp) {
  if (!rp) return false;
  if (rp.own_register === true) return !!rp.server_url && !rp.revoked_at;
  if (rp.own_register === false) return false;
  return !rp.local_path && !!rp.server_url && !rp.revoked_at;
}
function isConfirmedHostedRemoteProject(rp) {
  return isOwnRegisterRemoteProject(rp) && rp.hosted_confirmed === true;
}
async function projectActionCapabilities(projectId) {
  let shared = null;
  if (typeof document !== "undefined") {
    const detail = { capabilities: null };
    document.dispatchEvent(new CustomEvent("espejo:capabilities-request", { detail }));
    shared = detail.capabilities;
  }
  if (shared && Number(shared.project_id) === Number(projectId) && shared.role === "owner") return shared;
  return hubAdmissionCapabilities(projectId);
}
function hasMatrixAuthority(caps, projectId) {
  return !!caps && Number(caps.project_id) === Number(projectId) && caps.role === "owner";
}
function matrixActionAllowed(caps, action) {
  if (!caps) return false;
  const needed = MATRIX_ACTION_CAPABILITIES[action];
  return !needed || caps[needed] === true;
}
async function loadProjectTabData(tabId) {
  const state = tabStates[tabId];
  if (!state) return;
  if (tabId.startsWith("project-remote-")) return;
  const projectId = tabId.replace("project-", "");
  if (state.currentProject) {
    setCurrentProject(state.currentProject);
    setFilesCurrentPath(state.filesCurrentPath || "/");
    filesLoadDir();
    const capsCached = await projectActionCapabilities(projectId);
    const authorityCached = hasMatrixAuthority(capsCached, projectId);
    if (authorityCached) {
      stopPingStatusPolling();
    } else {
      startPingStatusPolling();
    }
    const btnForceSyncCached = document.getElementById(`pd-btn-force-sync-${tabId}`);
    if (btnForceSyncCached) btnForceSyncCached.style.display = authorityCached ? "" : "none";
    const btnSendServerCached = document.getElementById(`pd-btn-send-server-${tabId}`);
    if (btnSendServerCached) {
      btnSendServerCached.style.display = authorityCached && matrixActionAllowed(capsCached, "host") ? "" : "none";
      if (authorityCached) {
        try {
          updateProjectServerToggle(tabId, currentProject.id);
        } catch (e) {
        }
      }
    } else if (authorityCached) {
      try {
        updateProjectServerToggle(tabId, currentProject.id);
      } catch (e) {
      }
    }
    loadProjectExtensionRules(tabId);
  } else {
    try {
      const response = await apiRaw(`/api/projects?id=${projectId}`);
      const project = await response.json();
      state.currentProject = project;
      setCurrentProject(project);
      setFilesCurrentPath(state.filesCurrentPath || "/");
      const nameEl = document.getElementById(`pd-name-${tabId}`);
      const descEl = document.getElementById(`pd-desc-${tabId}`);
      const storageEl = document.getElementById(`pd-storage-${tabId}`);
      if (nameEl) nameEl.textContent = project.name;
      if (descEl) descEl.textContent = project.description || "";
      const changeBtn = '<button class="btn btn-secondary btn-sm" data-action="act_134" title="Cambiar ubicaci\xF3n" style="padding:1px 4px;font-size:var(--fs-xs);">\u{1F4C1}</button>';
      let folderName = "";
      if (storageEl) {
        const { storage_path: storagePath } = project || {};
        folderName = storagePath ? String(storagePath).split(/[\\/]/).filter(Boolean).pop() : "";
        storageEl.innerHTML = folderName ? `<span>${escapeHtml(folderName)}</span>` : `<span style="color:var(--warning,#ff9800)">Sin ubicaci\xF3n asignada</span>`;
        storageEl.classList.remove("u-js-hidden");
        storageEl.style.display = "";
      }
      const capsLoaded = await projectActionCapabilities(projectId);
      const authorityLoaded = hasMatrixAuthority(capsLoaded, projectId);
      const btnInvite = document.getElementById(`pd-btn-invite-${tabId}`);
      if (btnInvite) btnInvite.style.display = authorityLoaded && matrixActionAllowed(capsLoaded, "invite") ? "" : "none";
      const btnCorona = document.getElementById(`pd-btn-corona-${tabId}`);
      if (btnCorona) btnCorona.style.display = authorityLoaded && matrixActionAllowed(capsLoaded, "corona") ? "" : "none";
      const btnDelete = document.getElementById(`pd-btn-delete-${tabId}`);
      if (btnDelete) btnDelete.style.display = authorityLoaded && matrixActionAllowed(capsLoaded, "delete") ? "" : "none";
      const btnForceSyncLoaded = document.getElementById(`pd-btn-force-sync-${tabId}`);
      if (btnForceSyncLoaded) btnForceSyncLoaded.style.display = authorityLoaded ? "" : "none";
      const btnLockLoaded = document.getElementById(`pd-btn-lock-${tabId}`);
      if (btnLockLoaded) btnLockLoaded.style.display = authorityLoaded && matrixActionAllowed(capsLoaded, "lock") ? "" : "none";
      if (storageEl && authorityLoaded) {
        storageEl.innerHTML = folderName ? `<span>${escapeHtml(folderName)}</span> ${changeBtn}` : `<span style="color:var(--warning,#ff9800)">Sin ubicaci\xF3n asignada</span> ${changeBtn}`;
      }
      filesLoadDir();
      loadMembersSidebar2(tabId);
      if (authorityLoaded) {
        stopPingStatusPolling();
      } else {
        startPingStatusPolling();
      }
      const btnSendServerLoaded = document.getElementById(`pd-btn-send-server-${tabId}`);
      if (btnSendServerLoaded) {
        btnSendServerLoaded.style.display = authorityLoaded && matrixActionAllowed(capsLoaded, "host") ? "" : "none";
        if (authorityLoaded) {
          try {
            updateProjectServerToggle(tabId, project.id);
          } catch (e) {
          }
        }
      } else if (authorityLoaded) {
        try {
          updateProjectServerToggle(tabId, project.id);
        } catch (e) {
        }
      }
      loadProjectExtensionRules(tabId);
    } catch (e) {
      showToast("Error al cargar proyecto", "error");
    }
  }
}
async function loadRemoteProjectTabData(tabId) {
  const state = tabStates[tabId];
  if (!state) return;
  const remoteId = parseInt(tabId.replace("project-remote-", ""), 10);
  if (state.remoteProject) {
    renderRemoteProjectTab(tabId, state.remoteProject);
    return;
  }
  try {
    const response = await apiRaw("/api/remote-projects");
    if (!response.ok) throw new Error("status " + response.status);
    const list = await response.json();
    const rp = (list || []).find((r) => r.id === remoteId);
    if (!rp) {
      showToast("Proyecto remoto no encontrado", "error");
      return;
    }
    state.remoteProject = rp;
    renderRemoteProjectTab(tabId, rp);
  } catch (e) {
    showToast("Error al cargar proyecto remoto", "error");
  }
}
async function openRemoteChangesModal(remoteId) {
  try {
    const tabId = `project-remote-${remoteId}`;
    let rp = typeof tabStates !== "undefined" && tabStates[tabId] && tabStates[tabId].remoteProject || null;
    if (!rp) {
      const resp = await apiRaw("/api/remote-projects");
      if (!resp.ok) throw new Error("status " + resp.status);
      const list = await resp.json();
      rp = (list || []).find((r) => r.id === remoteId);
      if (rp && typeof tabStates !== "undefined" && tabStates[tabId]) tabStates[tabId].remoteProject = rp;
    }
    if (!rp) {
      showToast("Proyecto remoto no encontrado", "error");
      return;
    }
    dispatchOpenChanges(rp.project_id, isOwnRegisterRemoteProject(rp) ? "owner" : "collaborator", rp.global_project_id || void 0);
  } catch (e) {
    showToast("Error al abrir la revisi\xF3n", "error");
  }
}
function markBrowsePath(markId, state, allowMissing) {
  const mark = document.getElementById(markId);
  if (!mark) return;
  if (state === null) {
    mark.textContent = "";
    return;
  }
  if (state) {
    mark.textContent = "\u2713 existe";
    mark.style.color = "var(--success,#059669)";
    return;
  }
  if (allowMissing) {
    mark.textContent = "Todav\xEDa no existe: la crear\xE1s al mover la carpeta a mano.";
    mark.style.color = "var(--text-secondary)";
    return;
  }
  mark.textContent = "Esa ruta no existe en este equipo. Elige una sugerencia de la lista.";
  mark.style.color = "var(--error,#ef4444)";
}
async function refreshBrowseSuggestions(inputId, listId, markId) {
  const input = document.getElementById(inputId);
  const list = document.getElementById(listId);
  if (!input || !list) return;
  const st = browsePickerState2[inputId] || { ctl: null };
  const value = input.value;
  if (st.ctl) st.ctl.abort();
  st.ctl = new AbortController();
  browsePickerState2[inputId] = st;
  try {
    const resp = await apiRaw("/api/browse?current=" + encodeURIComponent(value), { signal: st.ctl.signal });
    if (!resp.ok) {
      markBrowsePath(markId, false, st.allowMissing);
      return;
    }
    const data = await resp.json();
    list.innerHTML = (data.directories || []).map((d) => `<option value="${escapeHtml(d.path)}">`).join("");
    markBrowsePath(markId, !!data.exists, st.allowMissing);
  } catch (e) {
    if (e && e.name === "AbortError") return;
    markBrowsePath(markId, false, st.allowMissing);
  }
}
async function loadDashboard() {
  if (serverMode) loadServerDashboard2();
  try {
    const [projectsRes, peersRes, activityRes, remoteProjectsRes, peerContactsRes] = await Promise.all([
      apiRaw("/api/projects"),
      apiRaw("/api/network/peers"),
      apiRaw("/api/activity?limit=20"),
      apiRaw("/api/remote-projects"),
      // 22.11-05 (D-16): contacts for the LAN peer DID auto-cross below.
      apiRaw("/api/contacts")
    ]);
    const projects = await projectsRes.json().catch(() => []) || [];
    setDashboardProjectsCache(Array.isArray(projects) ? projects : []);
    const peers = await peersRes.json().catch(() => []) || [];
    const activityData = await activityRes.json().catch(() => ({ activities: [], unread: 0 })) || {};
    const remoteProjects = await remoteProjectsRes.json().catch(() => []) || [];
    let peerContacts = [];
    try {
      if (peerContactsRes && peerContactsRes.ok) peerContacts = await peerContactsRes.json().catch(() => []) || [];
    } catch (e) {
    }
    if (peerContactsRes && peerContactsRes.ok) setLastContactsCache(peerContacts || []);
    const greeting = document.getElementById("dash-greeting");
    if (greeting) {
      const name = currentUser ? currentUser.display_name || currentUser.username : "";
      const greetingText = greeting.querySelector(".dash-greeting-text");
      if (greetingText) {
        greetingText.textContent = name ? `Bienvenido, ${name}` : "Bienvenido";
      } else {
        greeting.textContent = name ? `Bienvenido, ${name}` : "Bienvenido";
      }
    }
    const remoteJoinedProjects = (remoteProjects || []).filter((rp) => !isOwnRegisterRemoteProject(rp));
    const totalProjects = projects.length + remoteJoinedProjects.length;
    document.getElementById("stat-projects").textContent = totalProjects;
    document.getElementById("stat-peers").textContent = peers.length;
    updateActivityBadge(activityData.unread || 0);
    const projContainer = document.getElementById("dash-projects");
    const projectDetails = captureDashboardDetails(projContainer);
    if (projects.length === 0 && remoteJoinedProjects.length === 0) {
      projContainer.innerHTML = renderEmptyState({ message: "Sin proyectos todav\xEDa", hint: "Crea un proyecto local o \xFAnete a uno remoto con un token de invitaci\xF3n.", action: { variant: "primary", dataAction: "projects-new-project", text: "Nuevo proyecto" } });
    } else {
      const ownProjectsHtml = projects.map((p) => {
        const date = new Date(p.created_at).toLocaleDateString("es-ES", { day: "2-digit", month: "short", year: "numeric" });
        const pendingCount = p.pending_count || 0;
        const isLocked = p.locked_until_synced || p.LockedUntilSynced;
        const lockAria = isLocked ? "true" : "false";
        const lockTitle = isLocked ? "Desbloquear proyecto" : "Bloquear proyecto";
        const lockClass = isLocked ? "btn-secondary dash-lock-locked is-locked" : "btn-outline";
        const roleBadge = `<span class="badge badge-info dash-role-badge">propio</span>`;
        const lockBadge = isLocked ? `<span class="dash-lock-badge-slot" data-lock-badge="${p.id}"><span class="badge badge-warning dash-lock-badge" title="Los colaboradores no pueden enviar cambios hasta que sincronices">Bloqueado</span></span>` : `<span class="dash-lock-badge-slot" data-lock-badge="${p.id}"></span>`;
        const hasServerContactsDash = (lastContactsCache || []).some((c) => {
          const su = String(c && c.server_url ? c.server_url : "").trim();
          return su !== "" && /:\/\//.test(su);
        });
        const isSentToServerDash = (remoteProjects || []).some((rp) => rp.project_id === p.id && isConfirmedHostedRemoteProject(rp));
        const serverToggleBtn = hasServerContactsDash ? isSentToServerDash ? `<button class="btn btn-success btn-sm dash-host-toggle dash-host-available dash-host-server" data-send-server-project="${p.id}" data-action="projects-revoke-server" data-project-id="${p.id}" title="Proyecto en servidor: clic para pasarlo a local" aria-label="En servidor">En servidor</button>` : isLocked ? `<button class="btn btn-outline btn-sm dash-host-toggle dash-icon-btn is-lock-blocked" data-send-server-project="${p.id}" data-locked="true" disabled aria-disabled="true" title="Proyecto bloqueado: desbloqu\xE9alo para enviarlo al servidor" aria-label="Env\xEDo a servidor bloqueado">\u2601</button>` : `<button class="btn btn-outline btn-sm dash-host-toggle dash-host-available dash-host-local dash-icon-btn dash-send-accent" data-send-server-project="${p.id}" data-action="projects-send-server" data-project-id="${p.id}" title="Servidor disponible: clic para alojar este proyecto" aria-label="Enviar a servidor">\u2601</button>` : "";
        return `<div class="dash-card project-card" data-role="owner" data-project-id="${p.id}" data-locked="${isLocked ? "true" : "false"}" data-action="projects-open" data-project-id="${p.id}" data-project-name="${escapeHtml(p.name)}">
                    <div class="dash-card-head">
                        <div class="dash-card-head-main">
                            <div class="dash-card-identity">
                                <span class="dash-card-name" title="${escapeHtml(p.name)}">${escapeHtml(p.name)}</span>
                                ${roleBadge}
                                ${lockBadge}
                                ${serverToggleBtn}
                            </div>
                            <div class="dash-card-status">
                                <span class="conn-presence" id="conn-presence-owner-${p.id}"></span>
                                <span id="conn-progress-owner-${p.id}">Sin actividad</span>
                            </div>
                        </div>
                        <div class="dash-card-actions">
                            <button class="btn btn-primary btn-sm dash-icon-btn" data-force-sync="${p.id}" data-action="projects-force-sync" data-project-id="${p.id}" title="Forzar env\xEDo" aria-label="Forzar env\xEDo">\u{1F4E4}</button>
                            ${p.storage_path ? `<button class="btn btn-secondary btn-sm dash-icon-btn" data-action="projects-open-folder" data-project-id="${p.id}" title="Abrir carpeta" aria-label="Abrir carpeta">\u{1F4C1}</button>` : ""}
                            <button class="btn ${lockClass} btn-sm dash-icon-btn" data-lock-project="${p.id}" data-action="projects-lock" data-project-id="${p.id}" role="switch" aria-checked="${lockAria}" title="${lockTitle}" aria-label="${lockTitle}">\u{1F512}</button>
                            <button class="dash-cambios-btn dash-changes-control ${pendingCount > 0 ? "has-changes" : ""}" data-cambios-btn="${p.id}" data-cambios-role="owner" data-action="projects-open-changes" data-project-id="${p.id}" title="${pendingCount > 0 ? `Revisar ${pendingCount} cambio${pendingCount === 1 ? "" : "s"}` : "Sin cambios pendientes"}" aria-label="${pendingCount > 0 ? `Cambios pendientes: ${pendingCount}` : "Sin cambios pendientes"}">
                                <span class="progress-ring" id="conn-bar-owner-${p.id}" aria-hidden="true"></span>
                                <span class="dash-changes-core">${pendingCount > 0 ? pendingCount : ""}</span>
                            </button>
                        </div>
                    </div>
                </div>`;
      }).join("");
      const remoteProjectsHtml = remoteJoinedProjects.map((rp) => {
        const lockBanner = rp.locked_until_synced ? `<div class="lock-banner" style="background:var(--warning);color:var(--warning-text);padding:var(--space-2) var(--space-3);border-radius:var(--radius-md);margin-bottom:var(--space-3);display:flex;align-items:center;gap:var(--space-2);">
                        <span>\u{1F512}</span>
                        <strong>Proyecto bloqueado por el propietario</strong> \u2014 debes sincronizar para continuar.
                        <button class="btn btn-primary btn-sm ml-auto" data-action="projects-remote-pull" data-remote-id="${rp.id}">Sincronizar ahora</button>
                      </div>` : "";
        const rpName = (rp.project_name || "").trim();
        const rpTitle = rpName || `Proyecto remoto #${rp.project_id}`;
        const roleBadge = `<span class="badge badge-secondary dash-role-badge">remoto</span>`;
        const incomingCount = rp.incoming_count || 0;
        const canSync = rp.local_path && !rp.revoked_at;
        const metaParts = [rp.server_url || "", rp.revoked_at ? "Revocado" : "", rpName ? "" : "sin nombre"].filter(Boolean);
        return `<div class="dash-card project-card" data-role="remote" data-project-id="${rp.id}" data-remote-id="${rp.id}" data-action="projects-open-remote-folder">
                    ${lockBanner}
                    <div class="dash-card-head">
                        <div class="dash-card-head-main">
                            <div class="dash-card-identity">
                                <span class="dash-card-name" title="${escapeHtml(rpTitle)}">${escapeHtml(rpTitle)}</span>
                                ${roleBadge}
                            </div>
                            <div class="dash-card-status">
                                <span class="conn-presence" id="conn-presence-remote-${rp.id}"></span>
                                <span id="conn-progress-remote-${rp.id}">Sin actividad</span>
                            </div>
                        </div>
                        <div class="dash-card-actions">
                            ${canSync ? `<button class="btn btn-primary btn-sm dash-icon-btn" data-action="projects-remote-push" data-remote-id="${rp.id}" title="Enviar cambios" aria-label="Enviar cambios">\u{1F4E4}</button>` : ""}
                            ${canSync ? `<button class="btn btn-secondary btn-sm dash-icon-btn" data-action="projects-remote-pull" data-remote-id="${rp.id}" title="Recibir cambios" aria-label="Recibir cambios">\u{1F4E5}</button>` : ""}
                            ${canSync ? `<button class="btn btn-secondary btn-sm dash-icon-btn" data-action="projects-remote-backup" data-remote-id="${rp.id}" title="Copias de seguridad" aria-label="Copias de seguridad">\u{1F4BE}</button>` : ""}
                            <button class="btn btn-secondary btn-sm dash-icon-btn" data-action="projects-remote-relocate" data-remote-id="${rp.id}" title="Cambiar ubicaci\xF3n" aria-label="Cambiar ubicaci\xF3n">\u{1F4C1}</button>
                            <span class="dash-action-sep" aria-hidden="true"></span>
                            <button class="btn btn-danger btn-sm dash-icon-btn" data-action="projects-remote-remove" data-remote-id="${rp.id}" title="Quitar proyecto remoto" aria-label="Quitar proyecto remoto">\u2717</button>
                            <button class="dash-cambios-btn dash-changes-control ${incomingCount > 0 ? "has-changes" : ""}" data-cambios-btn="${rp.id}" data-cambios-role="remote" data-action="projects-remote-review" data-remote-id="${rp.id}" title="${incomingCount > 0 ? `Revisar ${incomingCount} cambio${incomingCount === 1 ? "" : "s"} entrante${incomingCount === 1 ? "" : "s"}` : "Sin cambios entrantes"}" aria-label="${incomingCount > 0 ? `Cambios entrantes: ${incomingCount}` : "Sin cambios entrantes"}">
                                <span class="progress-ring" id="conn-bar-remote-${rp.id}" aria-hidden="true"></span>
                                <span class="dash-changes-core">${incomingCount > 0 ? incomingCount : ""}</span>
                            </button>
                        </div>
                    </div>
                    <div class="dash-card-submeta">${escapeHtml(metaParts.join(" \xB7 "))}</div>
                </div>`;
      }).join("");
      projContainer.innerHTML = ownProjectsHtml + remoteProjectsHtml;
      renderConnectionBlocks2(remoteJoinedProjects);
    }
    restoreDashboardDetails(projContainer, projectDetails);
    dashboardProjectsCache.forEach((p) => syncLockedUi(p.id, isProjectLockedState(p.id)));
    const peersContainer = document.getElementById("dash-peers");
    const peersStat = document.getElementById("stat-peers");
    const peersByDid = /* @__PURE__ */ new Map();
    const peerByContactId = /* @__PURE__ */ new Map();
    const unmatchedPeers = (peers || []).filter((p) => {
      const match = (peerContacts || []).find((c) => lanPeerFusesIntoContact(p, c));
      if (!match) return true;
      if (match.did) peersByDid.set(match.did, p);
      peerByContactId.set(match.id, p);
      return false;
    });
    let peersHtml = "";
    if (unmatchedPeers.length === 0 && peers.length === 0) {
      peersHtml = renderEmptyState({ message: "No hay otros PCs detectados en la red.", hint: "Aseg\xFArate de que los otros equipos est\xE9n encendidos y en la misma red local." });
    } else {
      peersHtml = unmatchedPeers.map((p) => {
        const lastSeen = new Date(p.last_seen).toLocaleTimeString("es-ES");
        const peerDid = p.did || "";
        const knownContact = (peerContacts || []).find((c) => lanPeerFusesIntoContact(p, c)) || null;
        const peerAction = !peerDid ? "" : knownContact ? '<span class="text-secondary" style="font-size:var(--fs-xs);white-space:nowrap;">En contactos \u2713</span>' : `<button class="btn btn-secondary btn-sm" data-peer-did="${escapeHtml(peerDid)}" data-peer-name="${escapeHtml(p.hostname || p.ip)}" data-action="projects-add-peer" title="Agregar este PC a tus contactos">A\xF1adir contacto</button>`;
        const peerActionBtn = !peerDid ? "" : knownContact ? '<span class="text-secondary" style="font-size:var(--fs-xs);white-space:nowrap;">En contactos \u2713</span>' : `<button class="btn btn-secondary btn-sm" data-peer-did="${escapeHtml(peerDid)}" data-peer-name="${escapeHtml(p.hostname || p.ip)}" data-action="projects-add-peer" title="A\xF1adir este PC a tus contactos">A\xF1adir contacto</button>`;
        return `<div class="dash-card dash-peer-lean">
                    <div class="dash-card-head">
                        <div class="dash-card-head-main">
                            <div class="dash-card-identity">
                                <span class="dash-card-name" style="font-weight:600;" title="${escapeHtml(p.hostname || p.ip)}">${escapeHtml(p.hostname || p.ip)}</span>
                                <span class="text-secondary" style="font-size:var(--fs-xs);white-space:nowrap;">${escapeHtml(p.ip)}:${p.port}</span>
                            </div>
                            <div class="dash-card-status">
                                <span>v${escapeHtml(p.version || "?")}</span>
                                <span>Visto: ${escapeHtml(lastSeen)}</span>
                            </div>
                        </div>
                        <div class="dash-card-actions">
                            <button class="btn btn-primary btn-sm dash-icon-btn" data-action="projects-share-peer" data-peer-ip="${escapeHtml(p.ip)}" data-peer-port="${escapeHtml(String(p.port || 0))}" data-peer-host="${escapeHtml(p.hostname || p.ip)}" title="Compartir proyecto con este PC" aria-label="Compartir proyecto">\u2709</button>
                            ${peerActionBtn}
                        </div>
                    </div>
                </div>`;
      }).join("");
    }
    const contactsHtml = await buildConnectionsCards(peerContacts, peersByDid, peerByContactId);
    const groupTitle = (show, label) => show ? `<div class="dash-column-group-title">${label}</div>` : "";
    const contactsCount = contactsHtml ? (peerContacts || lastContactsCache || []).length : 0;
    if (!hasActiveInlineEdit(peersContainer)) {
      const peerDetails = captureDashboardDetails(peersContainer);
      if (!contactsHtml) {
        peersContainer.innerHTML = peersHtml;
      } else if (!unmatchedPeers.length) {
        peersContainer.innerHTML = contactsHtml;
      } else {
        peersContainer.innerHTML = groupTitle(true, "Personas") + contactsHtml + groupTitle(true, "En la red") + peersHtml;
      }
      restoreDashboardDetails(peersContainer, peerDetails);
      bindConnectionsCards(peersContainer);
      restoreContactExtraStates(peersContainer);
    }
    if (peersStat) peersStat.textContent = String(contactsCount + unmatchedPeers.length);
    renderPendingSharesInConexiones(pendingSharesStore.state);
    renderPendingProjectShares(pendingSharesStore.state);
    await loadRemoteProjects();
    await loadIncomingShares();
  } catch (e) {
    console.error("Dashboard error:", e);
  }
}
function toggleContactExtra(id, button) {
  const el = document.getElementById("contact-extra-" + id);
  if (!el) return;
  el.hidden = !el.hidden;
  const open = !el.hidden;
  try {
    localStorage.setItem(CONTACT_EXTRA_KEY + id, open ? "1" : "0");
  } catch (e) {
  }
  button.textContent = open ? "\u25BE" : "\u25B8";
  button.setAttribute("aria-expanded", open ? "true" : "false");
}
function restoreContactExtraStates(root) {
  if (!root) return;
  root.querySelectorAll('[id^="contact-extra-"]').forEach((el) => {
    const id = el.id.slice("contact-extra-".length);
    let open = false;
    try {
      open = localStorage.getItem(CONTACT_EXTRA_KEY + id) === "1";
    } catch (e) {
    }
    el.hidden = !open;
    const button = el.parentElement?.querySelector(`[data-action="projects-toggle-contact-extra"][data-contact-id="${id}"]`);
    if (button) {
      button.textContent = open ? "\u25BE" : "\u25B8";
      button.setAttribute("aria-expanded", open ? "true" : "false");
    }
  });
}
async function buildConnectionsCards(contacts, peersByDid, peerByContactId) {
  const list = contacts && contacts.length ? contacts : lastContactsCache || [];
  if (!list.length) return "";
  let connByUser = lastConnectionsCache;
  try {
    const resp = await apiRaw("/api/projects/connections");
    if (resp.ok) {
      const conns = await resp.json().catch(() => []);
      const m = /* @__PURE__ */ new Map();
      (conns || []).forEach((cn) => m.set(cn.user_id, cn));
      connByUser = m;
      setLastConnectionsCache(m);
    }
  } catch (e) {
  }
  const sharedByContactId = /* @__PURE__ */ new Map();
  await Promise.all(list.map(async (c) => {
    let shared = { their_projects_where_i_collaborate: [], my_projects_where_they_collaborate: [] };
    try {
      const r = await apiRaw("/api/contacts/" + c.id + "/shared-projects");
      if (r.ok) shared = await r.json().catch(() => shared) || shared;
    } catch (e) {
    }
    sharedByContactId.set(c.id, shared);
  }));
  const viewModels = buildConnectionsViewModel({
    contacts: list,
    sharedByContactId,
    connectionsByUserId: connByUser,
    peersByDid,
    peerByContactId,
    nameFor: displayContactName
  });
  const vmById = new Map(viewModels.map((m) => [m.id, m]));
  const cards = list.map((c) => {
    const vm = vmById.get(c.id);
    const shared = sharedByContactId.get(c.id);
    const model = vm || buildConnectionCardModel(c, shared, connByUser.get(c.id), void 0, displayContactName);
    const displayName = escapeHtml(model.displayName);
    let lanHtml = "";
    const lanPeer = model.peer;
    if (lanPeer) {
      const lanHost = (lanPeer.hostname || lanPeer.ip || "").replace(/'/g, "\\'");
      const lanSeen = lanPeer.last_seen ? new Date(lanPeer.last_seen).toLocaleTimeString("es-ES") : "";
      lanHtml = `<div class="contact-lan-row"><span class="label">En la red:</span> ${escapeHtml(lanPeer.hostname || lanPeer.ip || "")}<span class="text-secondary text-xs"> ${escapeHtml(lanPeer.ip || "")}${lanPeer.port ? ":" + lanPeer.port : ""}${lanSeen ? " \xB7 " + escapeHtml(lanSeen) : ""}</span> <span class="text-secondary text-xs">En contactos \u2713</span></div>`;
    }
    const isServerContactCard = (c.kind || "") === "server";
    const serverBadge = isServerContactCard ? '<span class="badge badge-info dash-role-badge">Servidor</span>' : "";
    const primaryAction = isServerContactCard ? "" : buildLanCardAction(c, lanPeer);
    const outgoingReq = c.did ? outgoingRequestForDid(pendingSharesStore.state, c.did) : null;
    const inviteStateHtml = outgoingReq ? '<div class="contact-hub-row"><span class="label">Solicitud:</span> enviada \u2014 esperando que el contacto la acepte</div>' : "";
    const activity = formatContactActivity(c.last_seen);
    return `
            <div class="dash-card connection-card" data-contact-id="${c.id}">
                <div class="dash-card-head connection-card-title">
                    <div class="dash-card-head-main">
                        <div class="dash-card-identity">
                            <input type="text" class="contact-name-input" value="${displayName}" readonly data-original="${displayName}" title="${displayName}" style="min-width:0;max-width:180px;border:none;padding:0;font-weight:600;background:transparent;" />
                            ${serverBadge}
                        </div>
                        <div class="dash-card-status">
                            <span style="color:${activity.active ? "var(--success)" : "var(--text-secondary)"};">${escapeHtml(activity.text)}</span>
                        </div>
                    </div>
                    <div class="dash-card-actions">
                        ${primaryAction}
                        <button class="btn btn-secondary btn-sm dash-icon-btn contact-alerts-btn" id="contact-alerts-trigger-${c.id}" data-action="contact-alerts" data-remote-user-id="${escapeHtml(String(c.remote_user_id ?? ""))}" title="Ver actividad de este contacto" aria-label="Ver actividad">\u{1F514}</button>
                        <button class="btn btn-secondary btn-sm dash-icon-btn contact-edit-btn" data-action="contact-edit" data-contact-id="${escapeHtml(String(c.id))}" title="Editar nombre" aria-label="Editar nombre">\u270F</button>
                        <button class="btn btn-secondary btn-sm dash-icon-btn" data-action="projects-toggle-contact-extra" data-contact-id="${c.id}" title="M\xE1s informaci\xF3n" aria-label="M\xE1s informaci\xF3n" aria-expanded="false">\u25B8</button>
                    </div>
                </div>
                <div id="contact-extra-${c.id}" hidden class="dash-card-submeta" style="margin-top:4px;">
                    ${renderContactHub(c, shared)}
                    ${lanHtml}
                    ${inviteStateHtml ? `<div style="margin-top:4px;">${inviteStateHtml}</div>` : ""}
                </div>
                <div class="contact-save-btns hidden" style="margin-top:6px;display:flex;gap:4px;">
                    <button class="btn btn-primary btn-sm" data-action="contact-save" data-contact-id="${escapeHtml(String(c.id))}">Guardar</button>
                    <button class="btn btn-secondary btn-sm" data-action="contact-cancel" data-contact-id="${escapeHtml(String(c.id))}">Cancelar</button>
                </div>
            </div>
        `;
  });
  return cards.join("");
}
function bindConnectionsCards(container) {
  if (!container) return;
  container.querySelectorAll(".connection-card").forEach((card) => {
    const id = parseInt(card.dataset.contactId, 10);
    if (id) bindLeaveSharedProjectButtons(card, id);
  });
  container.querySelectorAll('[data-action="invite-general"]').forEach((btn) => {
    btn.addEventListener("click", (e) => {
      openGeneralInvite(parseInt(e.currentTarget.dataset.contactId, 10));
    });
  });
}
function waitForProject(projectId) {
  const target = String(projectId);
  return new Promise((resolve) => {
    if (currentProject && String(currentProject.id) === target) return resolve();
    let waited = 0;
    const iv = setInterval(() => {
      if (currentProject && String(currentProject.id) === target || waited >= 3e3) {
        clearInterval(iv);
        resolve();
      }
      waited += 100;
    }, 100);
  });
}
async function addPeerAsContact(btn) {
  const did = btn && btn.dataset ? btn.dataset.peerDid || "" : "";
  const hostname = btn && btn.dataset ? btn.dataset.peerName || "" : "";
  if (!did) return;
  if (btn) btn.disabled = true;
  try {
    const resp = await apiRaw("/api/contacts");
    const contacts = resp.ok ? await resp.json().catch(() => []) : [];
    const existing = (contacts || []).find((c) => c.did && c.did === did);
    if (existing) {
      showToast(`Ya es contacto: ${existing.display_name || existing.username || "contacto"}`, "info");
      await loadDashboard();
      return;
    }
    const result2 = await submitDidContact({
      did,
      displayName: hostname,
      existingContacts: contacts || [],
      createContact: (payload) => contactsApi.create(payload.remote_user_id, payload.display_name, payload.tailcat_addr, payload.did),
      updateContactName: (id, name) => contactsApi.update(id, name),
      inviteContact: async (created) => {
        if (created && created.id) {
          try {
            await inviteContact(created.id);
          } catch (e) {
          }
        }
      }
    });
    if (result2.outcome === "invalid") {
      showToast(result2.message, "error");
      return;
    }
    showToast(
      result2.outcome === "duplicate-merged" ? result2.message : `Contacto agregado: ${hostname || "nuevo contacto"}`,
      result2.outcome === "duplicate-merged" ? "warning" : result2.tone || "success"
    );
    await loadDashboard();
  } catch (e) {
    const msg = e && e.data && e.data.error || "Error de conexi\xF3n";
    showToast(msg, "error");
  } finally {
    if (btn) btn.disabled = false;
  }
}
async function openProjectFolder(id) {
  try {
    const resp = await apiRaw(`/api/projects/open-folder?project_id=${id}`, { method: "POST" });
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      showToast(err.error || "No se pudo abrir la carpeta", "error");
      return;
    }
    const data = await resp.json().catch(() => ({}));
    if (data && (data.opened || data.message === "Carpeta abierta en el explorador de archivos")) {
      showToast("Carpeta abierta en el explorador de archivos", "success");
      return;
    }
    if (data && data.path) {
      try {
        await copyToClipboard(data.path);
        showToast("Ruta copiada al portapapeles: " + data.path, "info");
        return;
      } catch (_) {
      }
      const copyBox = prompt("Copia esta ruta manualmente:", data.path);
      if (copyBox !== null) showToast("Ruta lista para copiar", "info");
      return;
    }
    showToast("Carpeta del proyecto abierta", "success");
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
async function openRemoteProjectFolder(id) {
  try {
    const resp = await apiRaw(`/api/remote-projects/open-folder?id=${id}`, { method: "POST" });
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      showToast(err.error || "No se pudo abrir la carpeta", "error");
      return;
    }
    showToast("Carpeta abierta en el explorador de archivos", "success");
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
async function closeCreatedProject() {
  closeModal("create-project-modal");
  const nameEl = document.getElementById("project-name");
  const descEl = document.getElementById("project-desc");
  const storageEl = document.getElementById("project-storage");
  if (nameEl) nameEl.value = "";
  if (descEl) descEl.value = "";
  if (storageEl) storageEl.value = "";
  markProjectStorageExists(null);
  await loadDashboard();
}
function matchCreatedProject(list, { name, storage_path: storage, id } = {}) {
  const norm = (s) => String(s || "").trim().replace(/\\/g, "/").toLowerCase();
  const targetStorage = norm(storage);
  const targetName = norm(name);
  if (id) {
    const byId = list.filter((p) => p && (p.id === id || p.Id === id || String(p.id) === String(id)));
    return byId.length === 1 ? byId[0] : null;
  }
  const matches = list.filter((p) => p && norm(p.name) === targetName && norm(p.storage_path) === targetStorage);
  return matches.length === 1 ? matches[0] : null;
}
async function reconcileCreatedProject(name, storage, id) {
  showToast("Est\xE1 tardando; verificando\u2026", "warning");
  let serverReachable = false;
  let matched = null;
  try {
    const listResp = await apiRaw("/api/projects");
    serverReachable = true;
    const list = await listResp.json().catch(() => []);
    matched = matchCreatedProject(list, { name, storage_path: storage, id });
  } catch (err) {
    if (err && typeof err.status === "number") serverReachable = true;
  }
  if (matched) {
    await closeCreatedProject();
    showToast("Proyecto creado; ha tardado m\xE1s de lo esperado", "success");
    return;
  }
  if (serverReachable) {
    showToast("No se pudo confirmar; revisa si se cre\xF3", "error");
  } else {
    showToast("Error de conexi\xF3n", "error");
  }
}
async function createProject() {
  const name = document.getElementById("project-name").value;
  const desc = document.getElementById("project-desc").value;
  const storage = document.getElementById("project-storage").value.trim();
  if (!name) {
    showToast("Nombre del proyecto requerido", "warning");
    return;
  }
  if (!storage) {
    showToast("La ubicaci\xF3n f\xEDsica es obligatoria. Indica la carpeta local donde vivir\xE1n los archivos del proyecto.", "warning");
    return;
  }
  const btn = document.querySelector('#create-project-modal [data-testid="create-project-btn"]');
  if (btn && btn.disabled) return;
  if (btn) {
    btn.disabled = true;
    btn.textContent = "Creando\u2026";
  }
  let createdId = null;
  try {
    const response = await apiRaw("/api/projects", {
      method: "POST",
      body: JSON.stringify({ name, description: desc, storage_path: storage })
    });
    if (response.ok) {
      try {
        createdId = (await response.json()).id || null;
      } catch {
        createdId = null;
      }
      if (createdId) {
        await closeCreatedProject();
        return;
      }
      await reconcileCreatedProject(name, storage, null);
      return;
    }
    const body = await response.json().catch(() => ({}));
    if (response.status === 400 && body.error && body.error.indexOf("no existe en el servidor") !== -1) {
      showToast(body.error, "error");
    } else {
      showToast("Error al crear proyecto: " + (body.error || response.status), "error");
    }
  } catch (e) {
    await reconcileCreatedProject(name, storage, createdId);
  } finally {
    if (btn) {
      btn.disabled = false;
      btn.textContent = "Crear";
    }
  }
}
async function openProject(id, name) {
  try {
    const response = await apiRaw(`/api/projects?id=${id}`);
    const project = await response.json();
    openProjectTab(id, name);
    tabStates[`project-${id}`].currentProject = project;
    setCurrentProject(project);
    const tabId = `project-${id}`;
    const nameEl = document.getElementById(`pd-name-${tabId}`);
    const descEl = document.getElementById(`pd-desc-${tabId}`);
    const storageEl = document.getElementById(`pd-storage-${tabId}`);
    if (nameEl) nameEl.textContent = project.name;
    if (descEl) descEl.textContent = project.description || "";
    if (storageEl) {
      const { storage_path: storagePath } = project || {};
      const folderName = storagePath ? String(storagePath).split(/[\\/]/).filter(Boolean).pop() : "";
      storageEl.innerHTML = folderName ? `<span>${escapeHtml(folderName)}</span>` : '<span style="color:var(--warning,#ff9800)">Sin ubicaci\xF3n asignada</span>';
      storageEl.classList.remove("u-js-hidden");
      storageEl.style.display = "";
    }
    const capsOpen = await projectActionCapabilities(id);
    const authorityOpen = hasMatrixAuthority(capsOpen, id);
    const btnInvite = document.getElementById(`pd-btn-invite-${tabId}`);
    if (btnInvite) btnInvite.style.display = authorityOpen && matrixActionAllowed(capsOpen, "invite") ? "" : "none";
    const btnCorona = document.getElementById(`pd-btn-corona-${tabId}`);
    if (btnCorona) btnCorona.style.display = authorityOpen && matrixActionAllowed(capsOpen, "corona") ? "" : "none";
    const btnDelete = document.getElementById(`pd-btn-delete-${tabId}`);
    if (btnDelete) btnDelete.style.display = authorityOpen && matrixActionAllowed(capsOpen, "delete") ? "" : "none";
    const btnLock = document.getElementById(`pd-btn-lock-${tabId}`);
    if (btnLock) {
      btnLock.style.display = authorityOpen && matrixActionAllowed(capsOpen, "lock") ? "" : "none";
      const isLocked = project.LockedUntilSynced || project.locked_until_synced;
      btnLock.setAttribute("aria-checked", isLocked ? "true" : "false");
      btnLock.innerHTML = isLocked ? "\u{1F512} Bloqueado" : "\u{1F512} Bloquear";
      btnLock.title = isLocked ? "Desbloquear proyecto" : "Bloquear hasta sincronizar";
      btnLock.classList.toggle("is-locked", !!isLocked);
      btnLock.classList.toggle("dash-lock-locked", !!isLocked);
      btnLock.className = `btn ${isLocked ? "btn-warning dash-lock-locked is-locked" : "btn-secondary"} btn-sm`;
      const cachedProject = dashboardProjectsCache.find((p) => p && Number(p.id) === Number(id));
      if (cachedProject) {
        cachedProject.LockedUntilSynced = !!isLocked;
        cachedProject.locked_until_synced = !!isLocked;
      }
    }
    const btnForceSync = document.getElementById(`pd-btn-force-sync-${tabId}`);
    if (btnForceSync) btnForceSync.style.display = authorityOpen ? "" : "none";
    const btnSendServer = document.getElementById(`pd-btn-send-server-${tabId}`);
    if (btnSendServer) btnSendServer.style.display = authorityOpen && matrixActionAllowed(capsOpen, "host") ? "" : "none";
    if (authorityOpen) updateProjectServerToggle(tabId, id);
    setFilesCurrentPath("/");
    tabStates[tabId].filesCurrentPath = "/";
    filesLoadDir();
  } catch (e) {
    showToast("Error al cargar proyecto", "error");
  }
}
function isProjectLockedState(projectId) {
  const pid = Number(projectId);
  const cached = dashboardProjectsCache.find((p) => p && Number(p.id) === pid);
  if (cached) return !!(cached.LockedUntilSynced || cached.locked_until_synced);
  if (currentProject && Number(currentProject.id) === pid) {
    return !!(currentProject.LockedUntilSynced || currentProject.locked_until_synced);
  }
  return false;
}
function syncLockedUi(projectId, locked, explicitBtn) {
  const pid = Number(projectId);
  const cached = dashboardProjectsCache.find((p) => p && Number(p.id) === pid);
  if (cached) {
    cached.LockedUntilSynced = locked;
    cached.locked_until_synced = locked;
  }
  if (currentProject && Number(currentProject.id) === pid) {
    currentProject.LockedUntilSynced = locked;
    currentProject.locked_until_synced = locked;
  }
  Object.keys(tabStates || {}).forEach((key) => {
    const st = tabStates[key];
    if (st && st.currentProject && Number(st.currentProject.id) === pid) {
      st.currentProject.LockedUntilSynced = locked;
      st.currentProject.locked_until_synced = locked;
    }
  });
  const lockButtons = [...document.querySelectorAll(`[data-lock-project="${pid}"]`)];
  if (explicitBtn && !lockButtons.includes(explicitBtn)) lockButtons.push(explicitBtn);
  lockButtons.forEach((btn) => {
    const card = btn.closest(".dash-card");
    if (card) card.dataset.locked = locked ? "true" : "false";
    btn.setAttribute("aria-checked", locked ? "true" : "false");
    btn.classList.toggle("is-locked", locked);
    btn.classList.toggle("dash-lock-locked", locked);
    btn.classList.toggle("btn-warning", locked);
    btn.classList.toggle("btn-secondary", !locked);
    const title = locked ? "Desbloquear proyecto" : "Bloquear proyecto";
    btn.title = title;
    btn.setAttribute("aria-label", title);
    btn.innerHTML = btn.id && btn.id.startsWith("pd-btn-lock-") ? locked ? "\u{1F512} Bloqueado" : "\u{1F512} Bloquear" : "\u{1F512}";
  });
  document.querySelectorAll(`[data-lock-badge="${pid}"]`).forEach((slot) => {
    slot.innerHTML = locked ? '<span class="badge badge-warning dash-lock-badge" title="Los colaboradores no pueden enviar cambios hasta que sincronices">Bloqueado</span>' : "";
  });
  document.querySelectorAll(`[data-send-server-project="${pid}"]:not(.dash-host-server)`).forEach((btn) => {
    btn.classList.toggle("is-lock-blocked", locked);
    btn.classList.toggle("dash-send-accent", !locked);
    if (locked) btn.classList.remove("dash-host-available", "dash-host-local");
    btn.dataset.locked = locked ? "true" : "false";
    btn.setAttribute("aria-disabled", locked ? "true" : "false");
    btn.disabled = locked;
    if (locked) {
      btn.title = "Proyecto bloqueado: desbloqu\xE9alo para enviarlo al servidor";
    } else if (btn.id && btn.id.startsWith("pd-btn-send-server-")) {
      btn.title = "Enviar proyecto a un servidor";
    } else if ((btn.textContent || "").trim() === "En servidor") {
      btn.title = "Proyecto en servidor: clic para pasarlo a local";
    } else {
      btn.title = "Servidor disponible: clic para alojar este proyecto";
    }
  });
  document.querySelectorAll(`[data-force-sync="${pid}"]`).forEach((btn) => {
    btn.classList.add("btn-primary");
    btn.classList.remove("btn-secondary");
    btn.title = "Forzar env\xEDo (disponible aunque el proyecto est\xE9 bloqueado)";
  });
  const tabKey = `project-${pid}`;
  if (tabStates && Object.prototype.hasOwnProperty.call(tabStates, tabKey)) {
    updateProjectServerToggle(tabKey, pid);
  }
}
async function lockProject2(projectId, btnEl) {
  const pid = projectId ?? currentProject?.id;
  if (!pid) return;
  const btn = btnEl ?? document.getElementById(`pd-btn-lock-${activeTabId}`);
  const original = btn?.innerHTML;
  const unlocking = btn?.getAttribute("aria-checked") === "true";
  let completed = false;
  if (btn) {
    btn.disabled = true;
    btn.innerHTML = unlocking ? '<span class="spinner-sm"></span> Desbloqueando...' : '<span class="spinner-sm"></span> Bloqueando...';
  }
  try {
    const resp = await apiRaw(unlocking ? "/api/projects/unlock" : "/api/projects/lock", {
      method: "POST",
      body: JSON.stringify({ project_id: pid })
    });
    if (resp.ok) {
      completed = true;
      showToast(unlocking ? "Proyecto desbloqueado" : "Proyecto bloqueado hasta sincronizar", "success");
      syncLockedUi(pid, !unlocking, btn);
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast(err.error || (unlocking ? "Error al desbloquear" : "Error al bloquear"), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  } finally {
    if (btn) {
      btn.disabled = false;
      if (!completed && original !== void 0) btn.innerHTML = original;
    }
  }
}
async function forceSyncProject2(projectId) {
  const pid = projectId ?? currentProject?.id;
  if (!pid) return;
  if (!await ConfirmationModal.show("Enviar los cambios al colaborador? Los recibir\xE1 en su pr\xF3xima sincronizaci\xF3n.")) return;
  const btn = document.getElementById(`pd-btn-force-sync-${activeTabId}`);
  const original = btn?.innerHTML;
  if (btn) {
    btn.disabled = true;
    btn.innerHTML = '<span class="spinner-sm"></span> Enviando...';
  }
  try {
    const resp = await apiRaw("/api/projects/force-sync", {
      method: "POST",
      body: JSON.stringify({ project_id: pid })
    });
    if (resp.ok) {
      showToast("Env\xEDo iniciado: el colaborador recibir\xE1 los cambios en su pr\xF3xima sincronizaci\xF3n", "success");
      await refreshPendingState2();
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast(err.error || "Error al enviar", "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  } finally {
    if (btn) {
      btn.disabled = false;
      btn.innerHTML = original;
    }
  }
}
async function deleteProject() {
  if (!currentProject) return;
  if (!await ConfirmationModal.show(`Eliminar el proyecto "${currentProject.name}"? Esta acci\xF3n no se puede deshacer.`)) return;
  try {
    let hosted = false;
    try {
      const rpResp = await apiRaw("/api/remote-projects");
      if (rpResp.ok) {
        const rows = await rpResp.json().catch(() => []);
        hosted = (Array.isArray(rows) ? rows : []).some((rp) => rp && rp.project_id === currentProject.id && !rp.revoked_at);
      }
    } catch (e) {
      hosted = false;
    }
    if (hosted) {
      let revocationOK = false;
      try {
        revocationOK = !!await revokeFromServer(currentProject.id, { skipConfirmation: true, silent: true });
      } catch (e) {
        revocationOK = false;
      }
      if (!revocationOK) {
        showToast("No se pudo quitar el proyecto del servidor; el proyecto local se conserva", "error");
        return;
      }
    }
    const response = await apiRaw(`/api/projects?id=${currentProject.id}`, { method: "DELETE" });
    if (response.ok) {
      closeTab(activeTabId);
      showToast(hosted ? "Proyecto eliminado; borrado en servidor solicitado" : "Proyecto eliminado", "success");
    } else {
      const err = await response.json();
      showToast(err.error || "Error al eliminar proyecto", "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  }
}
async function loadMembersSidebar2(tabId) {
  const project = typeof tabStates !== "undefined" && tabStates[tabId] && tabStates[tabId].currentProject || currentProject;
  if (!project) return;
  try {
    const [membersResp, invitesResp, knownResp] = await Promise.all([
      apiRaw(`/api/projects/members?project_id=${project.id}`),
      apiRaw(`/api/projects/invites?project_id=${project.id}`),
      apiRaw(`/api/projects/known-members?project_id=${project.id}`)
    ]);
    const members2 = await membersResp.json();
    const invites2 = invitesResp.ok ? await invitesResp.json() : [];
    const known = knownResp.ok ? await knownResp.json() : [];
    const container = document.getElementById(`pd-members-${tabId}`);
    const capsMembers = await projectActionCapabilities(project.id);
    const authorityMembers = hasMatrixAuthority(capsMembers, project.id);
    console.debug(
      "[22.10-03 members] tab=%s project=%s members=%d authority=%s owner=%s me=%s revokeExposed=%s",
      tabId,
      project.id,
      (members2 || []).length,
      authorityMembers,
      project.owner_id,
      currentUser && currentUser.id,
      typeof confirmRevokeMember === "function"
    );
    let html = "";
    if (!members2 || members2.length === 0) {
      html += renderEmptyState({ message: "No hay miembros" });
    } else {
      html += (members2 || []).filter((m) => {
        if (m.is_server || m.type === "server") return false;
        const uname = (m.username || m.display_name || "").toLowerCase();
        if (!m.remote && uname.includes("servidor")) return false;
        return true;
      }).map((m) => {
        const rawName = m.display_name || m.username || "";
        const displayName = escapeHtml(rawName);
        const folderPath = escapeHtml(m.folder_path);
        const isOwnerRow = m.user_id === project.owner_id;
        const accessLabel = escapeHtml(isOwnerRow ? "Propietario" : "Colaborador");
        const avatarInitial = escapeHtml(rawName ? rawName.charAt(0).toUpperCase() : "");
        const isCurrentUser = m.user_id === currentUser.id;
        const originInvite = m.user_id > 0 ? (invites2 || []).find((inv) => inv.used_by === m.user_id) : null;
        let originChip = "";
        if (originInvite) {
          const when = originInvite.used_at ? escapeHtml(formatLastChecked(originInvite.used_at)) : "";
          originChip = `<div class="member-origin">De invitaci\xF3n${when ? ` \xB7 usada ${when}` : ""}</div>`;
        }
        let actionHtml = "";
        if (authorityMembers && !isOwnerRow && !isCurrentUser && m.remote && m.did) {
          actionHtml = `
                        <button class="btn btn-danger btn-sm" data-action="revoke-member" data-user-id="0" data-did="${escapeHtml(m.did)}" data-user-name="${displayName}">Revocar</button>`;
        } else if (authorityMembers && !isOwnerRow && !isCurrentUser && !m.remote && m.user_id > 0) {
          actionHtml = `
                        <button class="btn btn-secondary btn-sm" data-action="force-sync" data-user-id="${m.user_id}" title="Enviar los cambios no persistentes de este proyecto a ${displayName} para su revisi\xF3n">Enviar</button>
                        <button class="btn btn-danger btn-sm" data-action="revoke-member" data-user-id="${m.user_id}" data-user-name="${displayName}">Revocar</button>`;
        } else if (!authorityMembers && isCurrentUser) {
          actionHtml = `<button class="btn btn-secondary btn-sm" data-action="leave-project" data-user-id="${m.user_id}">Abandonar proyecto</button>`;
        }
        return `
                <div class="member-row">
                    <div class="member-avatar">${avatarInitial}</div>
                    <div class="member-info">
                        <div class="member-name">${displayName} ${isOwnerRow ? '<span style="color:var(--accent);font-size:var(--fs-xs);font-weight:600;">Propietario</span>' : ""}</div>
                        <div class="member-folder">${folderPath} (${accessLabel})</div>
                        ${originChip}
                    </div>
                    ${actionHtml}
                </div>
                `;
      }).join("");
    }
    if (authorityMembers && invites2 && invites2.length > 0) {
      const sortedInvites = invites2.slice().sort((a, b) => {
        const stateRank = (inv) => inv.used ? 2 : new Date(inv.expires_at) > /* @__PURE__ */ new Date() ? 0 : 1;
        return stateRank(a) - stateRank(b) || new Date(b.expires_at) - new Date(a.expires_at);
      });
      html += '<div class="member-section-divider"></div><h4 style="margin:var(--space-3) 0 var(--space-2);">Invitaciones generadas</h4>';
      html += sortedInvites.map((inv) => {
        const token = inv.token;
        const serverUrl = inv.server_url || "";
        const shareLink = serverUrl ? `${serverUrl}/join?join_token=${encodeURIComponent(token)}` : token;
        const folderPath = escapeHtml(inv.folder_path);
        const accessLabel = "Colaborador";
        const expires = escapeHtml(formatLastChecked(inv.expires_at));
        const pending = !inv.used && new Date(inv.expires_at) > /* @__PURE__ */ new Date();
        let stateChip = '<span class="text-muted">Usada</span>';
        if (pending) {
          stateChip = '<span class="badge">Pendiente</span>';
        } else if (!inv.used) {
          stateChip = '<span class="badge-pending">Vencida</span>';
        }
        const copyBtn = pending ? `<button class="btn btn-secondary btn-sm" data-action="copy-invite" data-link="${escapeHtml(shareLink)}" title="Copiar enlace de invitaci\xF3n">Copiar enlace</button>` : "";
        const deleteBtn = pending ? `<button class="btn btn-danger btn-sm" data-action="delete-invite" data-invite-id="${inv.id}" title="Borrar esta invitaci\xF3n pendiente">Borrar</button>` : "";
        let usedTrail = "";
        if (inv.used && (inv.used_by || inv.used_at)) {
          const consumer = inv.used_by ? (members2 || []).find((m) => m.user_id === inv.used_by) : null;
          const who = consumer ? escapeHtml(consumer.display_name || consumer.username) : inv.used_by ? `usuario ${escapeHtml(String(inv.used_by))}` : "";
          const when = inv.used_at ? escapeHtml(formatLastChecked(inv.used_at)) : "";
          const parts = [];
          if (who) parts.push(`usada por ${who}`);
          if (when) parts.push(when);
          if (parts.length) usedTrail = `<div class="member-folder">${parts.join(" \xB7 ")}</div>`;
        }
        return `
                    <div class="member-row invite-row">
                        <div class="member-avatar">\u2709</div>
                        <div class="member-info">
                            <div class="member-name">Invitaci\xF3n a ${folderPath} (${accessLabel}) ${stateChip}</div>
                            <div class="member-folder">Expira: ${expires}</div>
                            ${usedTrail}
                        </div>
                        <div class="invite-actions">${copyBtn}${deleteBtn}</div>
                    </div>
                    `;
      }).join("");
    }
    let pendingMemberships = [];
    try {
      const dmResp = await apiRaw(`/api/sync/decision-matrix?project_id=${project.id}&role=owner`);
      if (dmResp.ok) {
        const dm = await dmResp.json().catch(() => ({}));
        pendingMemberships = Array.isArray(dm.pending_memberships) ? dm.pending_memberships : [];
      }
    } catch (e) {
    }
    const pendingSummaries = membershipPendingSummary(pendingMemberships, null);
    if (authorityMembers && pendingSummaries.length > 0) {
      html += '<div class="member-section-divider"></div><h4 style="margin:var(--space-3) 0 var(--space-2);">Pendientes de inclusi\xF3n</h4>';
      for (const s of pendingSummaries) {
        const firstChangeId = s.changeIds && s.changeIds[0] || 0;
        const numericChangeId = Number(firstChangeId);
        const validChangeId = Number.isInteger(numericChangeId) && numericChangeId > 0 ? numericChangeId : 0;
        const label = membershipPendingLinkHtml(s, escapeHtml);
        const displayName = escapeHtml(shortContactDID(s.did) || s.did);
        html += `
                <div class="member-row membership-pending-row" data-change-id="${validChangeId}">
                    <div class="member-info">
                        <div class="member-name">${displayName}</div>
                        <div class="member-folder">${label}</div>
                    </div>
                    <div class="invite-actions">
                        <button class="btn btn-primary btn-sm" data-action="act_138" data-did="${escapeHtml(s.did)}" data-change-id="${validChangeId}" data-project-id="${project.id}" title="Incluir este miembro">Incluir</button>
                        <button class="btn btn-danger btn-sm" data-action="act_139" data-did="${escapeHtml(s.did)}" data-change-id="${validChangeId}" data-project-id="${project.id}" title="No incluir; rechaza este cambio con motivo">No incluir</button>
                    </div>
                </div>
                `;
      }
    }
    if (authorityMembers && known && known.length > 0) {
      html += '<div class="member-section-divider"></div><h4 style="margin:var(--space-3) 0 var(--space-2);">Conexiones viables</h4>';
      html += known.map((m) => {
        const displayName = escapeHtml(m.display_name || m.username);
        const origin = escapeHtml(m.project_name || "");
        const avatarInitial = displayName ? displayName.charAt(0).toUpperCase() : "";
        return `
                <div class="member-row">
                    <div class="member-avatar">${avatarInitial}</div>
                    <div class="member-info">
                        <div class="member-name">${displayName}</div>
                        <div class="member-folder">${origin ? `Colabora en: ${origin}` : "Usuario de tus proyectos"}</div>
                    </div>
                    <button class="btn btn-primary btn-sm" data-action="invite-known" data-user-id="${m.user_id}" data-user-name="${displayName}">Invitar a este proyecto</button>
                </div>
                `;
      }).join("");
    }
    container.innerHTML = html;
    container.querySelectorAll(".membership-pending-link").forEach((link) => {
      link.addEventListener("click", (e) => {
        e.preventDefault();
        try {
          dispatchOpenChanges(project.id, void 0, project.global_id || void 0);
        } catch (err) {
        }
      });
    });
    container.querySelectorAll('[data-action="revoke-member"]').forEach((btn) => {
      btn.addEventListener("click", (e) => {
        const userId = parseInt(e.currentTarget.dataset.userId, 10);
        const userName = e.currentTarget.dataset.userName;
        const did = e.currentTarget.dataset.did || "";
        revokeTarget = { userId, did, userName, projectId: project.id };
        const nameEl = document.getElementById("revoke-member-name");
        if (nameEl) nameEl.textContent = userName;
        document.getElementById("revoke-cleanup-pending").checked = false;
        document.getElementById("revoke-cleanup-incoming").checked = false;
        document.getElementById("revoke-cleanup-exclusions").checked = false;
        document.getElementById("revoke-force-sync").checked = false;
        const revokeModal = document.getElementById("revoke-member-modal");
        const revokeTrigger = document.activeElement;
        if (revokeTrigger && revokeTrigger.id && revokeModal) {
          const rc = revokeModal.querySelector(".modal-content");
          if (rc) rc.dataset.triggerId = revokeTrigger.id;
        }
        revokeModal.classList.add("active");
        trapFocus(revokeModal);
      });
    });
    container.querySelectorAll('[data-action="leave-project"]').forEach((btn) => {
      btn.addEventListener("click", async (e) => {
        const userId = parseInt(e.currentTarget.dataset.userId, 10);
        if (!await ConfirmationModal.show("Abandonar este proyecto? Perder\xE1s el acceso a sus archivos.")) return;
        try {
          const resp = await apiRaw(`/api/projects/members?project_id=${project.id}&user_id=${userId}`, { method: "DELETE" });
          if (!resp.ok) {
            const err = await resp.json().catch(() => ({}));
            showToast(err.error || "Error al abandonar el proyecto", "error");
            return;
          }
          await loadMembersSidebar2(activeTabId);
        } catch (err) {
          showToast("Error al abandonar proyecto", "error");
        }
      });
    });
    container.querySelectorAll('[data-action="force-sync"]').forEach((btn) => {
      btn.addEventListener("click", async (e) => {
        const userId = parseInt(e.currentTarget.dataset.userId, 10);
        const member = (members2 || []).find((m) => m.user_id === userId);
        const name = member ? member.display_name || member.username : "este usuario";
        if (!await ConfirmationModal.show(
          `Enviar los cambios no persistentes de este proyecto a ${name} para revisi\xF3n?`,
          { title: "Enviar cambios", confirmText: "Enviar", variant: "primary" }
        )) return;
        try {
          const resp = await apiRaw("/api/sync/force-push", {
            method: "POST",
            body: JSON.stringify({ project_id: currentProject.id, target_user_ids: [userId] })
          });
          const data = await resp.json();
          if (!resp.ok) {
            showToast(data.error || "Error al enviar", "error");
            return;
          }
          const failed = data.failed || [];
          if (data.enqueued > 0 && failed.length === 0) {
            showToast(`Env\xEDo programado: los cambios no persistentes llegar\xE1n a ${name} para revisi\xF3n`, "success");
          } else if (data.enqueued > 0) {
            showToast(`Env\xEDo parcial: ${data.enqueued} programada(s), ${failed.length} fallida(s) (${failed.map((f) => f.reason).join(", ")})`, "warning");
          } else {
            showToast(`No se pudo programar: ${failed.map((f) => f.reason).join(", ")}`, "error");
          }
        } catch (err) {
          showToast("Error de conexi\xF3n", "error");
        }
      });
    });
    container.querySelectorAll('[data-action="delete-invite"]').forEach((btn) => {
      btn.addEventListener("click", async (e) => {
        const inviteId = parseInt(e.currentTarget.dataset.inviteId, 10);
        if (isNaN(inviteId)) return;
        const ok = await ConfirmationModal.show(
          "Esta acci\xF3n retirar\xE1 la invitaci\xF3n de la lista. Si alguien ya la ten\xEDa, el enlace dejar\xE1 de funcionar.",
          { title: "\xBFEst\xE1s seguro?", confirmText: "Borrar invitaci\xF3n", variant: "danger" }
        );
        if (!ok) return;
        try {
          const resp = await apiRaw(
            `/api/projects/invites?project_id=${project.id}&invite_id=${inviteId}`,
            { method: "DELETE" }
          );
          if (!resp.ok) {
            const data = await resp.json().catch(() => ({}));
            showToast(data.error || "No se pudo borrar la invitaci\xF3n", "error");
            return;
          }
          showToast("Invitaci\xF3n borrada", "success");
          await loadMembersSidebar2(activeTabId);
        } catch (err) {
          showToast("Error de conexi\xF3n", "error");
        }
      });
    });
    container.querySelectorAll('[data-action="copy-invite"]').forEach((btn) => {
      btn.addEventListener("click", async (e) => {
        const link = e.currentTarget.dataset.link;
        copyToClipboard(link).then(() => showToast("Enlace de invitaci\xF3n copiado", "success")).catch(() => showToast("No se pudo copiar el enlace", "error"));
      });
    });
    container.querySelectorAll('[data-action="invite-known"]').forEach((btn) => {
      btn.addEventListener("click", (e) => {
        const userId = parseInt(e.currentTarget.dataset.userId, 10);
        const userName = e.currentTarget.dataset.userName;
        openInviteKnownMember(userId, userName);
      });
    });
  } catch (e) {
    showToast("Error al cargar miembros", "error");
  }
}
async function confirmRevokeMember() {
  const target = revokeTarget;
  if (!target || !currentProject) {
    closeModal("revoke-member-modal");
    return;
  }
  const cleanupPending = document.getElementById("revoke-cleanup-pending").checked;
  const cleanupIncoming = document.getElementById("revoke-cleanup-incoming").checked;
  const cleanupExclusions = document.getElementById("revoke-cleanup-exclusions").checked;
  const forceSync = document.getElementById("revoke-force-sync").checked;
  closeModal("revoke-member-modal");
  try {
    const params = new URLSearchParams({
      project_id: target.projectId,
      ...target.did ? { did: target.did } : { user_id: target.userId },
      cleanup_pending: cleanupPending,
      cleanup_incoming: cleanupIncoming,
      cleanup_exclusions: cleanupExclusions,
      force_sync_non_persistent: forceSync
    });
    const resp = await apiRaw(`/api/projects/members?${params.toString()}`, { method: "DELETE" });
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      showToast(err.error || "Error al revocar miembro", "error");
      return;
    }
    showToast(`Acceso revocado a ${target.userName || ""}`, "success");
    await loadMembersSidebar2(activeTabId);
  } catch (err) {
    showToast("Error de conexi\xF3n: " + err.message, "error");
  }
  revokeTarget = null;
}
function showExclusionsWindow() {
  if (!currentProject) return;
  const modal = document.getElementById("exclusions-modal");
  if (!modal) return;
  const trigger = document.activeElement;
  const content = modal.querySelector(".modal-content");
  if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
  modal.classList.add("active");
  trapFocus(modal);
  loadProjectExclusions();
}
async function loadProjectExclusions() {
  const listEl = document.getElementById("exclusions-list");
  if (!listEl || !currentProject) return;
  try {
    const resp = await apiRaw(`/api/projects/exclusions?project_id=${currentProject.id}`);
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      showToast(err.error || "Error al cargar exclusiones", "error");
      return;
    }
    const exclusions = await resp.json();
    if (!Array.isArray(exclusions) || exclusions.length === 0) {
      listEl.innerHTML = renderEmptyState({ message: "No hay exclusiones activas." });
      return;
    }
    const capsExclusions = await projectActionCapabilities(currentProject.id);
    const authorityExclusions = hasMatrixAuthority(capsExclusions, currentProject.id);
    listEl.innerHTML = exclusions.map((ex) => {
      const path = escapeHtml(ex.resource_path || "");
      const reason = ex.reason ? `<span class="pd-exclusion-reason">${escapeHtml(ex.reason)}</span> \xB7 ` : "";
      const when = escapeHtml(formatLastChecked(ex.created_at));
      const undo = authorityExclusions && matrixActionAllowed(capsExclusions, "exclude") ? `<button class="btn btn-secondary btn-sm" data-action="projects-revert-exclusion" data-exclusion-id="${ex.id}">Re-incluir</button>` : "";
      return `
                <div class="pd-exclusion-row">
                    <div class="pd-exclusion-info">
                        <div class="pd-exclusion-path">${path}</div>
                        <div class="pd-exclusion-meta">${reason}<span class="pd-exclusion-time">${when}</span></div>
                    </div>
                    ${undo}
                </div>`;
    }).join("");
  } catch (e) {
    showToast("Error al cargar exclusiones", "error");
  }
}
async function revertProjectExclusion(exclusionId) {
  if (!currentProject) return;
  if (!await ConfirmationModal.show("Re-incluir este contenido? Volver\xE1 a pasar por revisi\xF3n en el pr\xF3ximo push.")) return;
  try {
    const resp = await apiRaw(`/api/projects/exclusions?project_id=${currentProject.id}&id=${exclusionId}`, { method: "DELETE" });
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      showToast(err.error || "Error al revertir la exclusi\xF3n", "error");
      return;
    }
    showToast("Contenido re-incluido", "success");
    loadProjectExclusions();
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  }
}
function showTrashWindow() {
  if (!currentProject) return;
  const modal = document.getElementById("trash-modal");
  if (!modal) return;
  const trigger = document.activeElement;
  const content = modal.querySelector(".modal-content");
  if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
  modal.classList.add("active");
  trapFocus(modal);
  loadProjectTrash();
  loadProjectSnapshots();
}
async function loadProjectTrash() {
  const listEl = document.getElementById("trash-list");
  const countEl = document.getElementById("trash-count");
  if (!listEl || !currentProject) return;
  try {
    const resp = await apiRaw(`/api/trash?project_id=${currentProject.id}`);
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      showToast(err.error || "Error al cargar la papelera", "error");
      return;
    }
    const payload = await resp.json();
    const items = Array.isArray(payload.items) ? payload.items : [];
    if (countEl) countEl.textContent = items.length > 0 ? `(${items.length})` : "";
    if (items.length === 0) {
      listEl.innerHTML = renderEmptyState({ message: "La papelera est\xE1 vac\xEDa." });
      return;
    }
    const days = payload.retention_days || 7;
    listEl.innerHTML = items.map((it) => {
      const path = escapeHtml(it.original_path || "");
      const when = escapeHtml(formatLastChecked(it.trashed_at));
      const size = it.size ? `<span class="pd-trash-size">${escapeHtml(formatBytes(it.size))}</span> \xB7 ` : "";
      return `
                <div class="pd-trash-row">
                    <div class="pd-trash-info">
                        <div class="pd-trash-path">${path}</div>
                        <div class="pd-trash-meta">${size}<span class="pd-trash-time">${when}</span> \xB7 se elimina en ${escapeHtml(String(days))} d\xEDas</div>
                    </div>
                    <div class="pd-trash-actions">
                        <button class="btn btn-secondary btn-sm" data-action="projects-restore-trash" data-item-id="${it.id}">Restaurar</button>
                        <button class="btn btn-danger btn-sm" data-action="projects-purge-trash" data-item-id="${it.id}">Eliminar ya</button>
                    </div>
                </div>`;
    }).join("");
  } catch (e) {
    showToast("Error al cargar la papelera", "error");
  }
}
async function restoreTrashItem(trashId) {
  if (!currentProject) return;
  try {
    const resp = await apiRaw("/api/trash/restore", { method: "POST", body: JSON.stringify({ id: trashId }) });
    const data = await resp.json().catch(() => ({}));
    if (!resp.ok) {
      showToast(data.error || "Error al restaurar el archivo", "error");
      return;
    }
    showToast("Restaurado en " + (data.restored_path || "tu carpeta"), "success");
    loadProjectTrash();
    filesLoadDir();
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  }
}
async function purgeTrashItem(trashId) {
  if (!currentProject) return;
  if (!await ConfirmationModal.show("Eliminar este archivo definitivamente? No se puede deshacer.")) return;
  try {
    const resp = await apiRaw("/api/trash/purge", { method: "POST", body: JSON.stringify({ id: trashId }) });
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      showToast(err.error || "Error al eliminar el archivo", "error");
      return;
    }
    showToast("Archivo eliminado definitivamente", "success");
    loadProjectTrash();
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  }
}
async function loadProjectSnapshots() {
  const section = document.getElementById("snapshots-section");
  const listEl = document.getElementById("snapshots-list");
  if (!section || !listEl || !currentProject) return;
  try {
    const caps = await projectActionCapabilities(currentProject.id);
    const authority = hasMatrixAuthority(caps, currentProject.id);
    if (!authority) {
      section.hidden = true;
      return;
    }
    section.hidden = false;
    const resp = await apiRaw(`/api/projects/snapshots?project_id=${currentProject.id}`);
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      listEl.innerHTML = renderEmptyState({ message: err.error || "Error al cargar las instant\xE1neas" });
      showToast(err.error || "Error al cargar las instant\xE1neas", "error");
      return;
    }
    const payload = await resp.json();
    const snapshots = Array.isArray(payload.snapshots) ? payload.snapshots : [];
    if (snapshots.length === 0) {
      listEl.innerHTML = renderEmptyState({ message: "No hay instant\xE1neas todav\xEDa." });
      return;
    }
    listEl.innerHTML = snapshots.map((snap) => {
      const name = escapeHtml(snap.name || "");
      const when = snap.created ? escapeHtml(formatLastChecked(snap.created)) : "";
      const size = escapeHtml(formatBytes(snap.bytes || 0));
      const files = escapeHtml(String(snap.files || 0));
      return `
                <div class="pd-trash-row">
                    <div class="pd-trash-info">
                        <div class="pd-trash-path"><code>${name}</code></div>
                        <div class="pd-trash-meta">${when} \xB7 ${size} \xB7 ${files} archivos</div>
                    </div>
                    <div class="pd-trash-actions">
                        <button class="btn btn-secondary btn-sm" data-action="projects-restore-snapshot" data-snapshot-name="${name}">Restaurar</button>
                        <button class="btn btn-danger btn-sm" data-action="projects-delete-snapshot" data-snapshot-name="${name}">Eliminar</button>
                    </div>
                </div>`;
    }).join("");
  } catch (e) {
    showToast("Error al cargar las instant\xE1neas", "error");
  }
}
async function createSnapshot() {
  if (!currentProject) return;
  if (!await ConfirmationModal.show("Crear una instant\xE1nea copia todo el \xE1rbol del proyecto y puede tardar un rato en proyectos grandes. \xBFContinuar?", { variant: "primary" })) return;
  try {
    const resp = await apiRaw("/api/projects/snapshot", { method: "POST", body: JSON.stringify({ project_id: currentProject.id, name: "" }) });
    const data = await resp.json().catch(() => ({}));
    if (!resp.ok) {
      showToast(data.error || "Error al crear la instant\xE1nea", "error");
      return;
    }
    showToast(data.name ? `Instant\xE1nea creada: ${data.name}` : "Instant\xE1nea creada", "success");
    loadProjectSnapshots();
  } catch (e) {
    showToast("Error al crear la instant\xE1nea", "error");
  }
}
async function restoreSnapshot(name) {
  if (!currentProject || !name) return;
  if (!await ConfirmationModal.show("Restaurar esta instant\xE1nea reemplaza el \xE1rbol actual; antes se guarda una copia de seguridad autom\xE1tica. \xBFContinuar?")) return;
  try {
    const resp = await apiRaw("/api/projects/snapshot/restore", { method: "POST", body: JSON.stringify({ project_id: currentProject.id, name }) });
    const data = await resp.json().catch(() => ({}));
    if (!resp.ok) {
      showToast(data.error || "Error al restaurar la instant\xE1nea", "error");
      return;
    }
    showToast(data.safety_snapshot ? `Instant\xE1nea restaurada (copia de seguridad: ${data.safety_snapshot})` : "Instant\xE1nea restaurada", "success");
    loadProjectSnapshots();
    filesLoadDir();
  } catch (e) {
    showToast("Error al restaurar la instant\xE1nea", "error");
  }
}
async function deleteSnapshot(name) {
  if (!currentProject || !name) return;
  if (!await ConfirmationModal.show("Eliminar esta instant\xE1nea? No se puede deshacer.")) return;
  try {
    const resp = await apiRaw("/api/projects/snapshot/delete", { method: "POST", body: JSON.stringify({ project_id: currentProject.id, name }) });
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      showToast(err.error || "Error al eliminar la instant\xE1nea", "error");
      return;
    }
    showToast("Instant\xE1nea eliminada", "success");
    loadProjectSnapshots();
  } catch (e) {
    showToast("Error al eliminar la instant\xE1nea", "error");
  }
}
function openInviteKnownMember(userId, userName, did, peer, serverUrl, tailcatAddr) {
  if (!currentProject) return;
  _inviteKnownDid = (did || "").trim();
  _invitePeer = peer && peer.ip && peer.port ? { ip: peer.ip, port: peer.port } : null;
  _inviteServerUrl = serverUrl || "";
  _inviteTailcatAddr = tailcatAddr || "";
  document.getElementById("invite-known-user").value = userId;
  document.getElementById("invite-known-user-label").value = userName;
  document.getElementById("invite-known-user-wrap").classList.remove("u-js-hidden");
  document.getElementById("invite-known-user-wrap").style.display = "";
  document.getElementById("invite-folder").value = "/";
  document.getElementById("invite-project-title").textContent = "Invitar a " + userName;
  const modal = document.getElementById("invite-project-modal");
  const trigger = document.activeElement;
  const content = modal.querySelector(".modal-content");
  if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
  modal.classList.add("active");
  trapFocus(modal);
}
function resetInviteKnownMember() {
  _inviteKnownDid = "";
  _invitePeer = null;
  _inviteServerUrl = "";
  _inviteTailcatAddr = "";
  const userInput = document.getElementById("invite-known-user");
  if (userInput) userInput.value = "";
  const wrap = document.getElementById("invite-known-user-wrap");
  if (wrap) wrap.style.display = "none";
  const title = document.getElementById("invite-project-title");
  if (title) title.textContent = "Invitar a Proyecto";
}
async function openGeneralInvite(contactId) {
  let contact = (typeof lastContactsCache !== "undefined" && lastContactsCache || []).find((c) => c.id === contactId);
  if (!contact) {
    try {
      const resp = await apiRaw("/api/contacts");
      if (resp.ok) {
        const contacts = await resp.json().catch(() => []);
        contact = (contacts || []).find((c) => c.id === contactId);
      }
    } catch (e) {
    }
  }
  if (!contact) {
    showToast("Contacto no encontrado", "error");
    return;
  }
  let invitePeer = null;
  try {
    const peersResp = await apiRaw("/api/network/peers");
    const peers = peersResp.ok ? await peersResp.json().catch(() => []) : [];
    invitePeer = resolveCardInvitePeer(contact, peers || []);
  } catch (e) {
  }
  pendingGeneralInvite = {
    contactId,
    did: contact.did || "",
    userId: contact.remote_user_id,
    name: displayContactName(contact),
    peer: invitePeer,
    serverUrl: contact.server_url || "",
    tailcatAddr: contact.tailcat_addr || ""
  };
  const sel = document.getElementById("invite-pick-project");
  if (sel) {
    sel.innerHTML = "";
    const placeholder = document.createElement("option");
    placeholder.value = "";
    placeholder.textContent = "Elige un proyecto\u2026";
    sel.appendChild(placeholder);
    try {
      const resp = await apiRaw("/api/projects");
      const projects = resp.ok ? await resp.json().catch(() => []) : [];
      (projects || []).forEach((p) => {
        const opt = document.createElement("option");
        opt.value = String(p.id);
        opt.textContent = p.name || "Proyecto " + p.id;
        sel.appendChild(opt);
      });
    } catch (e) {
    }
    sel.value = "";
  }
  const person = document.getElementById("invite-pick-person");
  if (person) person.textContent = pendingGeneralInvite.name;
  const modal = document.getElementById("invite-pick-project-modal");
  if (!modal) return;
  const trigger = document.activeElement;
  if (trigger && trigger.id) modal.querySelector(".modal-content").dataset.triggerId = trigger.id;
  modal.classList.add("active");
  trapFocus(modal);
  if (sel) sel.focus();
}
async function confirmGeneralInvite() {
  const target = pendingGeneralInvite;
  if (!target) return;
  const sel = document.getElementById("invite-pick-project");
  const pid = sel ? parseInt(sel.value, 10) : NaN;
  if (!pid) {
    showToast("Elige un proyecto para invitar a esta persona", "warning");
    return;
  }
  const pname = sel.options[sel.selectedIndex] ? sel.options[sel.selectedIndex].textContent : "Proyecto " + pid;
  pendingGeneralInvite = null;
  closeModal("invite-pick-project-modal");
  openProjectTab(pid, pname);
  await waitForProject(pid);
  openInviteKnownMember(target.userId, target.name, target.did, target.peer || null, target.serverUrl || "", target.tailcatAddr || "");
}
function cancelGeneralInvite() {
  pendingGeneralInvite = null;
  closeModal("invite-pick-project-modal");
}
async function inviteContact(contactId) {
  const contact = (typeof lastContactsCache !== "undefined" && lastContactsCache || []).find((c) => c.id === contactId);
  if (!contact) {
    showToast("Contacto no encontrado", "error");
    return;
  }
  let _remoteProjectsForGate = [];
  try {
    const _rpResp = await apiRaw("/api/remote-projects");
    if (_rpResp && _rpResp.ok) {
      _remoteProjectsForGate = await _rpResp.json().catch(() => []) || [];
    }
  } catch (e) {
  }
  if (isServerContact(contact, _remoteProjectsForGate)) {
    showToast("Este contacto ya es un colaborador alojado en el servidor", "info");
    return;
  }
  const project = currentProject;
  if (!project || !project.id) {
    showToast("Selecciona un proyecto para invitar", "warning");
    return;
  }
  let peer = null;
  try {
    const peersResp = await apiRaw("/api/network/peers");
    const peers = peersResp.ok ? await peersResp.json().catch(() => []) : [];
    peer = resolveCardInvitePeer(contact, peers || []) || null;
    if (!peer && contact.server_url) {
      try {
        const u = new URL(contact.server_url);
        const port = Number(u.port) || (u.protocol === "https:" ? 443 : 80);
        if (u.hostname && Number.isInteger(port) && port > 0 && port <= 65535) {
          peer = { ip: u.hostname, port };
        }
      } catch (e) {
      }
    }
  } catch (e) {
  }
  if (!peer && !contact.tailcat_addr && !contact.server_url) {
    showToast("No hay direcci\xF3n de red para este contacto; no se puede enviar la invitaci\xF3n.", "warning");
    return;
  }
  const body = buildCardInviteBody({
    projectId: project.id,
    userId: contact.remote_user_id || 0,
    folder: "/",
    access: "rw",
    joinerDid: contact.did || "",
    peer,
    tailcatAddr: contact.tailcat_addr || "",
    serverUrl: contact.server_url || ""
  });
  try {
    const response = await apiRaw("/api/network/share", {
      method: "POST",
      body: JSON.stringify(body)
    });
    const data = await response.json().catch(() => ({}));
    const sentPeer = !!(peer || contact.tailcat_addr || contact.server_url);
    const fb = cardInviteFeedback({ sentPeer, ok: response.ok, data, status: response.status });
    const delivered = response.ok && data && data.delivered === true;
    const parked = response.ok && data && data.parked === true;
    if (parked) {
      if (data.token) renderInviteLinkModal2(data);
      showToast("Invitaci\xF3n preparada: tu contacto la ver\xE1 al despertar.", "success");
    } else {
      if (response.ok && fb.showLink && data && data.token) renderInviteLinkModal2(data);
      showToast(fb.text, fb.kind);
    }
    if (delivered) {
      outgoingContactInvites.add(contactId);
      try {
        await loadServerDashboard2();
      } catch (e) {
      }
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
}
async function inviteToProject() {
  if (!currentProject) return;
  const folder = document.getElementById("invite-folder").value || "/";
  const access = "rw";
  const knownUserId = document.getElementById("invite-known-user").value;
  const btn = document.querySelector('#invite-project-modal [data-action="act_97"]');
  if (btn) {
    btn.disabled = true;
    btn.textContent = "Creando...";
  }
  if (knownUserId) {
    let peer = _invitePeer;
    try {
      const peersResp = await apiRaw("/api/network/peers");
      if (peersResp.ok) {
        const freshPeers = await peersResp.json().catch(() => []);
        const contact = { did: _inviteKnownDid, server_url: _inviteServerUrl };
        peer = resolveCardInvitePeer(contact, freshPeers || []) || null;
        if (!peer && _inviteServerUrl) {
          try {
            const u = new URL(_inviteServerUrl);
            const port = Number(u.port) || (u.protocol === "https:" ? 443 : 80);
            if (u.hostname && Number.isInteger(port) && port > 0 && port <= 65535) {
              peer = { ip: u.hostname, port };
            }
          } catch (e) {
          }
        }
      }
    } catch (e) {
    }
    const body = buildCardInviteBody({
      projectId: currentProject.id,
      userId: parseInt(knownUserId, 10),
      folder,
      access,
      joinerDid: _inviteKnownDid || "",
      peer,
      tailcatAddr: _inviteTailcatAddr || "",
      serverUrl: _inviteServerUrl || ""
    });
    try {
      const response = await apiRaw("/api/projects/members", {
        method: "POST",
        body: JSON.stringify(body)
      });
      const data = await response.json().catch(() => ({}));
      const sentPeer = !!(peer || _inviteTailcatAddr || _inviteServerUrl);
      const fb = cardInviteFeedback({ sentPeer, ok: response.ok, data, status: response.status });
      const parked = response.ok && data && data.parked === true;
      const directDelivered = response.ok && data && data.directDelivered === true;
      if (response.ok) {
        closeModal("invite-project-modal");
        resetInviteKnownMember();
        if (directDelivered) {
          showToast("Invitaci\xF3n entregada al colaborador; aparecer\xE1 en sus Pendientes al despertar.", "success");
        } else if (parked) {
          if (data.token) renderInviteLinkModal2(data);
          showToast("Invitaci\xF3n preparada: tu contacto la ver\xE1 al despertar.", "success");
        } else {
          if (fb.showLink && data && data.token) renderInviteLinkModal2(data);
          showToast(fb.text, fb.kind);
        }
        await loadMembersSidebar2(activeTabId);
      } else {
        showToast(fb.text, fb.kind);
      }
    } catch (e) {
      showToast("Error de conexi\xF3n: " + e.message, "error");
    }
    if (btn) {
      btn.disabled = false;
      btn.textContent = "Crear token";
    }
    return;
  }
  try {
    const response = await apiRaw("/api/projects/invites", {
      method: "POST",
      body: JSON.stringify({ project_id: currentProject.id, folder_path: folder, access, joiner_did: _inviteKnownDid || "" })
    });
    if (response.ok) {
      const invite = await response.json();
      closeModal("invite-project-modal");
      renderInviteLinkModal2(invite);
    } else {
      const body = await response.json().catch(() => ({}));
      showToast("Error al invitar: " + (body.error || response.status), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  }
  if (btn) {
    btn.disabled = false;
    btn.textContent = "Crear token";
  }
}
function copyInviteLink() {
  const input = document.getElementById("invite-link-url");
  if (!input) return;
  copyToClipboard(input.value).then(() => closeModal("invite-link-modal")).catch(() => {
    input.select();
    showToast("No se pudo copiar el enlace", "error");
  });
}
function updateActivityBadge(count) {
  const badge = document.getElementById("activity-badge");
  if (!badge) return;
  const n = Number(count) || 0;
  badge.textContent = n > 99 ? "99+" : String(n);
  badge.classList.remove("hidden");
  badge.classList.remove("u-js-hidden");
  badge.style.display = "";
}
function startPingStatusPolling() {
  if (pingStatusPollInterval) clearInterval(pingStatusPollInterval);
  checkPingStatus();
  pingStatusPollInterval = setInterval(() => {
    if (currentProject && activeTabId && activeTabId.startsWith("project-")) {
      checkPingStatus().catch(() => {
      });
    }
  }, 3e4);
}
function stopPingStatusPolling() {
  if (pingStatusPollInterval) {
    clearInterval(pingStatusPollInterval);
    pingStatusPollInterval = null;
  }
}
async function checkPingStatus(projectId) {
  const pid = projectId || currentProject && currentProject.id;
  if (!pid) return;
  try {
    const resp = await apiRaw(`/api/projects/ping-status?project_id=${pid}`);
    if (!resp.ok) return;
    const data = await resp.json();
    const incoming = data.notified_count || 0;
    const lastPing = data.last_ping_at;
    if (incoming > 0) {
      if (!document.title.startsWith("\u25CF ")) {
        document.title = "\u25CF " + originalDocumentTitle;
      }
    } else {
      if (document.title.startsWith("\u25CF ")) {
        document.title = originalDocumentTitle;
      }
    }
    if (incoming > 0 && (!lastKnownPingAt || lastPing && new Date(lastPing) > new Date(lastKnownPingAt))) {
      lastKnownPingAt = lastPing;
      showPingToast(incoming, lastPing);
    }
  } catch (e) {
  }
}
function showPingToast(incoming, lastPing) {
  const message = incoming === 1 ? "Cambios nuevos del propietario \u2014 1 archivo pendiente" : `Cambios nuevos del propietario \u2014 ${incoming} archivos pendientes`;
  const toast = document.createElement("div");
  toast.className = "toast toast-info";
  toast.setAttribute("role", "alert");
  toast.setAttribute("aria-live", "assertive");
  toast.innerHTML = `
        <span class="toast-icon" aria-hidden="true"><svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg></span>
        <div class="toast-content">
            <div class="toast-title">Informaci\xF3n</div>
            <div class="toast-message">${message}</div>
        </div>
        <button class="btn btn-primary btn-sm" data-action="projects-refresh">Actualizar</button>
        <button class="toast-close" aria-label="Cerrar" data-action="act_135">\xD7</button>
    `;
  const container = document.getElementById("toast-container");
  if (container) container.appendChild(toast);
}
async function refreshProject() {
  if (!currentProject || !activeTabId) return;
  try {
    showToast("Sincronizando con el propietario\u2026", "info");
    const tabId = activeTabId;
    if (tabId.startsWith("project-")) {
      await loadProjectTabData(tabId);
    }
    lastKnownPingAt = null;
    if (document.title.startsWith("\u25CF ")) {
      document.title = originalDocumentTitle;
    }
  } catch (e) {
    showToast("Error al sincronizar: " + e.message, "error");
  }
}
async function showPersistentPanel(showMarkForm = false, resourcePath = null) {
  if (!currentProject) return;
  const modal = document.getElementById("persistent-modal");
  const trigger = document.activeElement;
  const content = modal.querySelector(".modal-content");
  if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
  modal.classList.add("active");
  trapFocus(modal);
  loadProjectExtensionRules(`project-${currentProject.id}`);
  const capsPersistent = await projectActionCapabilities(currentProject.id);
  const authorityPersistent = hasMatrixAuthority(capsPersistent, currentProject.id);
  const markSection = document.getElementById("persistent-mark");
  const pathToUse = resourcePath !== null ? resourcePath : filesCurrentPath;
  if (authorityPersistent) {
    markSection.hidden = !showMarkForm;
    if (showMarkForm) {
      document.getElementById("persistent-mark-path").textContent = escapeHtml(pathToUse);
      document.getElementById("persistent-kind").value = "persistent";
    }
  } else {
    markSection.hidden = true;
  }
  const container = document.getElementById("persistent-list");
  container.setAttribute("aria-live", "polite");
  container.setAttribute("aria-label", "Recursos persistentes");
  container.innerHTML = renderSkeletonList(5);
  try {
    const resp = await apiRaw(`/api/projects/persistent?project_id=${currentProject.id}`);
    const list = await resp.json();
    if (!list || list.length === 0) {
      container.innerHTML = renderEmptyState({ message: 'No hay recursos protegidos. Selecciona una carpeta y usa el bot\xF3n "Reglas" para marcarla.' });
    } else {
      container.innerHTML = list.map((r) => {
        const kindLabel = r.kind === "project_file" ? "Archivo de proyecto" : "Persistente";
        const kindClass = r.kind === "project_file" ? " persistent-kind--project" : "";
        const autoLabel = ' \xB7 <span class="persistent-autosync-on">Auto-sincronizaci\xF3n activada</span>';
        const attrPath = escapeHtml(r.resource_path);
        const quitarBtn = authorityPersistent ? `<button class="btn btn-danger btn-sm" data-action="projects-unmark-persistent" data-attr-path="${attrPath}">Quitar</button>` : "";
        return `
                <div class="member-row" style="border-bottom:1px solid var(--border); padding:var(--space-4) 0;">
                    <div class="member-info">
                        <div class="member-name"><code style="color:var(--accent)">${escapeHtml(r.resource_path)}</code> <span class="persistent-kind${kindClass}">${kindLabel}</span></div>
                        <div class="member-folder">Protegido por ${escapeHtml(r.username)} desde ${new Date(r.created_at).toLocaleDateString("es-ES")}${autoLabel}</div>
                    </div>
                    ${quitarBtn}
                </div>
                `;
      }).join("");
    }
  } catch (e) {
    container.innerHTML = renderEmptyState({ message: "Error al cargar los recursos persistentes", hint: "Puede ser un problema temporal de conexi\xF3n.", action: { variant: "outline", dataAction: "projects-persistent", text: "Reintentar" } });
  }
}
async function confirmMarkPersistent() {
  if (!currentProject) return;
  const resourcePath = document.getElementById("persistent-mark-path").textContent;
  const kind = document.getElementById("persistent-kind").value;
  const kindLabel = kind === "project_file" ? "Archivo de proyecto" : "Persistente";
  const message = `Marcar ${resourcePath} como ${kindLabel}? El contenido llegar\xE1 autom\xE1ticamente al colaborador, sin revisi\xF3n archivo a archivo.`;
  if (!await ConfirmationModal.show(message, { variant: "primary" })) return;
  try {
    const resp = await apiRaw("/api/projects/persistent", {
      method: "POST",
      body: JSON.stringify({ project_id: currentProject.id, resource_path: resourcePath, kind })
    });
    if (resp.ok) {
      await showPersistentPanel(false);
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast(err.error || "Error al marcar como persistente", "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n", "error");
  }
}
async function unmarkPersistent(resourcePath) {
  if (!currentProject) return;
  if (!await ConfirmationModal.show("Quitar protecci\xF3n de " + resourcePath + "?")) return;
  try {
    const resp = await apiRaw(`/api/projects/persistent?project_id=${currentProject.id}&resource_path=${encodeURIComponent(resourcePath)}`, {
      method: "DELETE"
    });
    if (!resp.ok) {
      const err = await resp.json().catch(() => ({}));
      showToast(err.error || "Error al quitar la protecci\xF3n", "error");
      return;
    }
    await showPersistentPanel();
    filesLoadDir();
  } catch (e) {
    showToast("Error al quitar protecci\xF3n", "error");
  }
}

// web/static/features/sync/alerts-view.js
function activityActionLabel(action) {
  const labels = {
    upload: "subi\xF3 archivos en",
    delete: "elimin\xF3",
    mkdir: "cre\xF3 carpeta en",
    move: "movi\xF3",
    download: "descarg\xF3 de",
    sync_push_started: "empez\xF3 a enviar cambios en",
    sync_push_received: "recibi\xF3 cambios en",
    sync_push_failed: "no pudo enviar cambios en",
    sync_pull_started: "empez\xF3 a actualizar",
    sync_pull_received: "sirvi\xF3 cambios de",
    sync_pull_failed: "no pudo actualizar",
    sync_push_skipped: "omiti\xF3 un cambio excluido en",
    auto_sync_applied: "aplic\xF3 autom\xE1ticamente (auto-sync) en",
    changes_published: "public\xF3 nuevos cambios en",
    sync_completed: "complet\xF3 la sincronizaci\xF3n de",
    exclusion_created: "rechaz\xF3 definitivamente en",
    exclusion_reverted: "reintegr\xF3 en",
    permanent_refusal: "rechaz\xF3 definitivamente en revisi\xF3n",
    accepted: "acept\xF3 un cambio en",
    rejected: "rechaz\xF3 un cambio en",
    // 24.6-02 membership resolution trace
    membership_included: "incluy\xF3 a un miembro en",
    membership_excluded: "no incluy\xF3 a un miembro en"
  };
  return labels[action] || String(action || "actividad");
}
function activityActorName(activity) {
  const a = activity || {};
  return String(a.display_name || a.username || "alguien");
}
function activityTime(iso) {
  const t = new Date(iso);
  if (Number.isNaN(t.getTime())) return "\u2014";
  return t.toLocaleTimeString("es-ES");
}
function activityAlertHtml(activity) {
  const a = activity || {};
  const actor = escapeText(activityActorName(a));
  const action = escapeText(activityActionLabel(a.action));
  const path = a.path ? " " + escapeText(String(a.path)) : "";
  const when = escapeText(activityTime(a.created_at));
  const cls = a.is_new ? "activity-item activity-item-new" : "activity-item";
  return `<div class="${cls}" data-activity-id="${escapeAttr(String(a.id || 0))}"><div class="activity-body"><div class="activity-text">${actor} ${action}${path}</div><div class="activity-meta">${when}</div></div></div>`;
}
function expiredParkingAlertHtml(entry) {
  const e = entry || {};
  const label = escapeText(getParkingStateLabel(e) || "Retirado por la pol\xEDtica de retenci\xF3n sin decisi\xF3n");
  const target = e.target_path || e.path || e.name || "";
  const targetHtml = target ? " " + escapeText(String(target)) : "";
  const when = escapeText(activityTime(e.created_at));
  return `<div class="activity-item" data-expired-parking="true"><div class="activity-body"><div class="activity-text">${label}${targetHtml}</div><div class="activity-meta">${when}</div></div></div>`;
}
function membershipNoticeHtml(summary) {
  const s = summary || {};
  const count = Number(s.count ?? s.pending_count) || 0;
  if (count <= 0) return "";
  const label = count === 1 ? `${count} cambio pendiente` : `${count} cambios pendientes`;
  const nombre = typeof s.nombre === "string" ? s.nombre.trim() : "";
  const did = typeof s.did === "string" ? s.did : "";
  const who = nombre ? ` para ${escapeText(nombre)}` : did ? " para Contacto desconocido" : "";
  return `<div class="activity-item"><div class="activity-body"><div class="activity-text">${escapeText(label)}${who}</div></div></div>`;
}
function memberAddedHtml(memberName) {
  const nombre = typeof memberName === "string" ? memberName.trim() : "";
  if (!nombre) return "";
  return `<div class="activity-item"><div class="activity-body"><div class="activity-text">${escapeText(nombre)} se ha unido a tu proyecto</div></div></div>`;
}
function alertsPageInfoLabel(visible, total) {
  const v = Number(visible) || 0;
  const t = Number(total) || 0;
  return v === t ? `${v} alerta(s) reciente(s)` : `${v} de ${t} alerta(s) reciente(s)`;
}
var VIDEO_EXTENSIONS = /* @__PURE__ */ new Set([
  "mp4",
  "mov",
  "mkv",
  "avi",
  "mxf",
  "wmv",
  "flv",
  "webm",
  "m4v",
  "ts",
  "mts",
  "m2ts",
  "3gp",
  "ogv",
  "mpg",
  "mpeg"
]);
var LARGE_FILE_BYTES = 512 * 1024 * 1024;
function isLargeVideoChange(change) {
  const c = change || {};
  const path = String(c.path || c.target_path || "");
  const dot = path.lastIndexOf(".");
  if (dot < 0 || dot === path.length - 1) return false;
  if (!VIDEO_EXTENSIONS.has(path.slice(dot + 1).toLowerCase())) return false;
  const size = Number(c.size);
  return !Number.isFinite(size) || size <= 0 || size >= LARGE_FILE_BYTES;
}
function videoInclusionNoteHtml(change) {
  if (!isLargeVideoChange(change)) return "";
  return '<p class="scd-note" data-video-inclusion="true">V\xEDdeo grande: sin vista previa en la app. Si lo aceptas, el cambio se incluir\xE1 en el proyecto; \xE1brelo con la aplicaci\xF3n del sistema para decidir.</p>';
}
function alertsEmptyHtml(scoped, firstPage) {
  if (scoped) {
    return '<div class="empty-state"><span>Sin actividad de este contacto</span><span class="text-secondary text-xs">La actividad aparecer\xE1 aqu\xED cuando comparta o sincronice cambios.</span></div>';
  }
  if (!firstPage) {
    return '<div class="empty-state"><span>No hay m\xE1s alertas</span></div>';
  }
  return '<div class="empty-state"><span>No hay alertas</span><span class="text-secondary text-xs">Cuando haya actividad en tus proyectos, aparecer\xE1n aqu\xED.</span></div>';
}

// web/static/features/ui/ui-misc-actions.js
function actionEl3(ev) {
  const t = ev && ev.target;
  return t && t.closest ? t.closest("[data-action]") : null;
}
function initUiMiscActions() {
  delegateActions(/* @__PURE__ */ new Map([
    ["act_1", (ev) => {
      showProfileModal();
      closeMobileUserMenu();
    }],
    ["act_11", () => openAlertsPanel()],
    ["act_14", () => showProfileModal()],
    ["act_22", (ev) => {
      const el = actionEl3(ev);
      setSyncToastSilencedToggle(el ? el.checked : false);
    }],
    ["act_23", (ev) => copyIdentityToken(ev)],
    ["act_25", (ev) => {
      const el = actionEl3(ev);
      changeAlertsFilter(el ? el.value : "");
    }],
    ["act_51", () => resetInstance()],
    ["act_59", () => activityMarkAllSeen()],
    ["act_74", () => closeModal("profile-modal")],
    ["act_75", () => updateProfile()],
    ["act_124", () => closeAlertsPanel()],
    ["act_autostart_toggle", (ev) => {
      const el = actionEl3(ev);
      setAutostartToggle(el ? el.checked : false);
    }],
    ["act_autosync_interval_slide", (ev) => {
      const el = actionEl3(ev);
      setAutoSyncInterval(parseInt(el ? el.value : "", 10));
    }],
    ["act_62", () => closeModal("share-modal")],
    ["act_72", () => closeModal("accept-share-modal")],
    ["act_76", () => closeModal("create-user-modal")],
    ["act_78", () => closeModal("create-project-modal")],
    ["act_80", () => closeModal("join-project-modal")],
    ["act_82", () => closeModal("add-contact-did-modal")],
    ["act_84", () => closeModal("add-server-modal")],
    ["act_87", () => closeModal("server-share-modal")],
    ["act_91", () => closeModal("contact-share-modal")],
    ["act_96", () => closeModal("invite-project-modal")],
    ["act_98", () => closeModal("invite-link-modal")],
    ["act_100", () => closeModal("revoke-member-modal")],
    ["act_106", () => closeModal("persistent-modal")],
    ["act_107", () => closeModal("exclusions-modal")],
    ["act_108", () => closeModal("trash-modal")],
    ["act_110", () => closeModal("relocate-modal")],
    ["alerts-retry", () => loadAlertsPanelPage(0)]
  ]));
  document.addEventListener("espejo:open-contact-alerts", (ev) => {
    const detail = ev && ev.detail || {};
    openContactAlerts(detail.remoteUserId, detail.btnId ? document.getElementById(detail.btnId) : null);
  });
}
async function updateProfile() {
  const name = document.getElementById("profile-name").value.trim();
  if (!name) return;
  try {
    const resp = await apiRaw("/api/user/profile/update", {
      method: "PUT",
      body: JSON.stringify({ display_name: name })
    });
    if (resp.ok) {
      currentUser.display_name = name;
      updateUserDisplay();
      closeModal("profile-modal");
      loadIdentityCard();
    }
  } catch (e) {
  }
}
var cachedIdentity = null;
async function fetchIdentity() {
  try {
    const resp = await apiRaw("/api/identity");
    if (!resp.ok) return null;
    cachedIdentity = await resp.json();
    return cachedIdentity;
  } catch (e) {
    return cachedIdentity;
  }
}
async function loadIdentityCard() {
  const nameEl = document.getElementById("identity-display-name");
  const tokenEl = document.getElementById("identity-token");
  if (nameEl) {
    nameEl.textContent = currentUser ? currentUser.display_name || currentUser.username || "---" : "---";
  }
  const identity = await fetchIdentity();
  if (tokenEl) tokenEl.value = identity && identity.user_id ? identity.user_id : "";
}
async function copyIdentityToken(ev) {
  const group = ev && ev.target && ev.target.closest ? ev.target.closest(".form-group, .net-status-detail") : null;
  const sibling = group && group.querySelector('input[id$="-identity-token"], #identity-token');
  const candidates = [sibling, document.getElementById("identity-token"), document.getElementById("profile-identity-token")];
  let token = "";
  for (const candidate of candidates) {
    if (candidate && candidate.value) {
      token = candidate.value;
      break;
    }
  }
  if (!token) token = (await fetchIdentity() || {}).user_id || "";
  if (!token) {
    showToast("Token de identidad no disponible", "warning");
    return;
  }
  copyToClipboard(token).then(() => showToast("Token de identidad copiado", "success")).catch(() => showToast("No se pudo copiar el token", "error"));
}
async function getCurrentUserDID() {
  const identity = await fetchIdentity();
  return identity && identity.user_id ? identity.user_id : "";
}
async function loadAcercaDe() {
  const versionEl = document.getElementById("acerca-version");
  const buildEl = document.getElementById("acerca-build-date");
  const commitEl = document.getElementById("acerca-commit");
  if (!versionEl || !buildEl || !commitEl) return;
  try {
    const resp = await apiRaw("/api/version");
    const data = await resp.json();
    versionEl.textContent = data.version || "---";
    buildEl.textContent = data.build_date && data.build_date !== "unknown" ? data.build_date : "\u2014";
    commitEl.textContent = data.commit && data.commit !== "none" ? data.commit : "\u2014";
  } catch (e) {
    versionEl.textContent = "---";
  }
}
async function loadSyncToastSilenced() {
  try {
    const resp = await apiRaw("/api/settings/sync-toast-silenced");
    if (resp.ok) {
      const data = await resp.json();
      const silenced2 = parseSilencedResponse(data);
      setSyncToastSilenced(silenced2);
      const toggle = document.getElementById("sync-toast-silenced-toggle");
      if (toggle) toggle.checked = silenced2;
    }
  } catch (e) {
    console.error("[loadSyncToastSilenced]", e);
  }
}
async function setSyncToastSilencedToggle(enabled) {
  try {
    const resp = await apiRaw("/api/settings/sync-toast-silenced", {
      method: "POST",
      body: JSON.stringify(buildSilencedBody(enabled))
    });
    if (resp.ok) {
      const data = await resp.json();
      setSyncToastSilenced(mergeSilencedState(void 0, data));
    } else {
      showToast("No se pudo guardar la preferencia", "error");
    }
  } catch (e) {
    console.error("[setSyncToastSilencedToggle]", e);
    showToast("No se pudo guardar la preferencia", "error");
  }
}
async function loadAutostartSetting() {
  const toggle = document.getElementById("autostart-toggle");
  if (!toggle) return;
  const hint = document.getElementById("autostart-hint");
  try {
    const resp = await apiRaw("/api/settings/autostart");
    if (!resp.ok) {
      toggle.checked = false;
      toggle.disabled = true;
      if (hint) hint.textContent = "El arranque autom\xE1tico no est\xE1 disponible en este equipo.";
      return;
    }
    const data = await resp.json();
    toggle.disabled = false;
    toggle.checked = data.enabled === true;
    if (hint) {
      hint.textContent = data.enabled ? "EspejoSync se iniciar\xE1 al entrar en el sistema, minimizado en la bandeja." : "Act\xEDvalo para que EspejoSync se inicie al entrar en el sistema, minimizado en la bandeja.";
    }
  } catch (e) {
    console.error("[loadAutostartSetting]", e);
    toggle.checked = false;
    toggle.disabled = true;
    if (hint) hint.textContent = "No se pudo consultar el arranque autom\xE1tico.";
  }
}
async function setAutostartToggle(enabled) {
  const toggle = document.getElementById("autostart-toggle");
  try {
    const resp = await apiRaw("/api/settings/autostart", {
      method: "POST",
      body: JSON.stringify({ enabled })
    });
    if (!resp.ok) throw new Error("autostart POST rejected");
    if (toggle) toggle.checked = enabled;
    showToast(enabled ? "Arranque con el sistema activado" : "Arranque con el sistema desactivado", "info");
  } catch (e) {
    console.error("[setAutostartToggle]", e);
    if (toggle) toggle.checked = !enabled;
    showToast("No se pudo cambiar el arranque autom\xE1tico", "error");
  }
}
async function loadAutoSyncIntervalSetting() {
  const slider = document.getElementById("autosync-interval-slider");
  const valueEl = document.getElementById("autosync-interval-value");
  if (!slider || !valueEl) return;
  try {
    const resp = await apiRaw("/api/settings/autosync-interval");
    if (!resp.ok) return;
    const data = await resp.json();
    const seconds = Number(data.autosync_interval_seconds) || 5;
    slider.value = seconds;
    valueEl.textContent = seconds + "s";
  } catch (e) {
    console.error("[loadAutoSyncIntervalSetting]", e);
  }
}
async function setAutoSyncInterval(seconds) {
  const slider = document.getElementById("autosync-interval-slider");
  const valueEl = document.getElementById("autosync-interval-value");
  try {
    const resp = await apiRaw("/api/settings/autosync-interval", {
      method: "POST",
      body: JSON.stringify({ seconds })
    });
    if (!resp.ok) throw new Error("autosync interval POST rejected");
    const data = await resp.json();
    const s = Number(data.autosync_interval_seconds) || seconds;
    if (slider) slider.value = s;
    if (valueEl) valueEl.textContent = s + "s";
    showToast("Intervalo de auto-sync: " + s + "s", "info");
  } catch (e) {
    console.error("[setAutoSyncInterval]", e);
    showToast("No se pudo guardar el intervalo de auto-sync", "error");
  }
}
var appExtensionRulesController = null;
function mountAppExtensionRulesSetting() {
  const section = document.getElementById("settings-general");
  if (!section || document.getElementById("app-extension-rules-block")) return;
  section.insertAdjacentHTML("beforeend", extensionRulesControlHtml());
  const root = document.getElementById("app-extension-rules-block");
  appExtensionRulesController = createExtensionRulesController({
    root,
    api: apiRaw,
    onSaved: () => showToast("Reglas por extensi\xF3n guardadas.", "success"),
    onError: (phase) => showToast(
      phase === "invalid" ? "Extensi\xF3n no v\xE1lida. Usa un punto y hasta 15 caracteres." : phase === "load" ? "No se pudieron cargar las reglas por extensi\xF3n." : "No se pudieron guardar las reglas por extensi\xF3n.",
      "error"
    )
  });
  const add2 = document.getElementById("app-rule-add");
  const extInput = document.getElementById("app-rule-ext");
  const ruleSelect = document.getElementById("app-rule-value");
  if (add2) {
    add2.addEventListener("click", async () => {
      const result2 = await appExtensionRulesController.add(extInput?.value, ruleSelect?.value);
      if (result2) {
        if (extInput) extInput.value = "";
        renderAppRulesList(result2);
      }
    });
  }
  root?.addEventListener("click", async (event) => {
    const button = event.target.closest("[data-app-rule-remove]");
    if (!button) return;
    const result2 = await appExtensionRulesController.remove(button.dataset.appRuleRemove);
    if (result2) renderAppRulesList(result2);
  });
  appExtensionRulesController.load();
}
function renderAppRulesList(rules) {
  const list = document.getElementById("app-rules-list");
  if (!list) return;
  const labels = { persistent: "Persistente", project: "Proyecto" };
  const entries = Object.keys(rules || {}).sort();
  list.innerHTML = entries.length ? entries.map((ext) => `<li class="u-flex u-items-center u-gap-2" data-app-ext="${escapeHtml(ext)}"><code>${escapeHtml(ext)}</code><span class="text-secondary">${escapeHtml(labels[rules[ext]] || rules[ext])}</span><button type="button" class="btn btn-secondary btn-sm" data-app-rule-remove="${escapeHtml(ext)}" title="Quitar regla de ${escapeHtml(ext)}">Quitar</button></li>`).join("") : '<li class="text-secondary">Sin reglas globales</li>';
}
async function resetInstance() {
  const msg = "Resetear instancia: escribe RESET para confirmar. Se borrar\xE1n las copias custodiadas; se conservan las conexiones. Se crear\xE1 un backup en .espejosync/backup/pre-reset-<ts>.db.";
  const ok = await ConfirmationModal.show(msg, { title: "Resetear instancia", confirmText: "Resetear instancia", variant: "danger", requireInput: "RESET" });
  if (!ok) return false;
  try {
    const resp = await apiRaw("/api/server/reset", { method: "POST", body: JSON.stringify({ confirm: "RESET" }) });
    if (resp.ok) {
      showToast("Instancia reseteada. Reinicia la app para aplicar.", "success");
      setTimeout(() => {
        try {
          location.reload();
        } catch (e) {
        }
      }, 1500);
    } else {
      showToast("No se pudo resetear la instancia. Comprueba la conexi\xF3n y vuelve a intentarlo.", "error");
    }
  } catch (e) {
    console.error("[resetInstance] Error:", e);
    showToast("No se pudo resetear la instancia. Comprueba la conexi\xF3n y vuelve a intentarlo.", "error");
  }
  return false;
}
function setFieldErrorState(inputId, errorId, message) {
  const input = document.getElementById(inputId);
  const errorBox = document.getElementById(errorId);
  const hasError = Boolean(message);
  if (errorBox) {
    errorBox.textContent = hasError ? message : "";
    errorBox.style.display = hasError ? "" : "none";
  }
  if (!input) return;
  if (hasError) {
    input.setAttribute("aria-invalid", "true");
    input.setAttribute("aria-describedby", errorId);
  } else {
    input.setAttribute("aria-invalid", "false");
    input.removeAttribute("aria-describedby");
  }
}
function renderConnectionPresence(rp) {
  const el = document.getElementById(`conn-presence-remote-${rp.id}`);
  if (!el) return;
  if (!rp.last_seen_at) {
    el.className = "conn-presence conn-presence--none";
    el.textContent = "\u2014 Nunca";
    el.title = "Sin intercambios de sincronizaci\xF3n todav\xEDa. La presencia se deriva del tr\xE1fico de sincronizaci\xF3n real, no de latidos.";
    el.setAttribute("aria-label", "Nunca contactado");
    return;
  }
  const rel = formatLastChecked(rp.last_seen_at);
  if (rel && Date.now() - Date.parse(rp.last_seen_at) <= PRESENCE_WINDOW_MS) {
    el.className = "conn-presence conn-presence--ok";
    el.textContent = "\u25CF Alcanzable";
    el.title = `Alcanzable: el \xFAltimo intercambio real fue ${rel}. La presencia se deriva del tr\xE1fico de sincronizaci\xF3n, no de latidos.`;
    el.setAttribute("aria-label", `Alcanzable, \xFAltimo intercambio ${rel}`);
  } else {
    el.className = "conn-presence conn-presence--quiet";
    el.textContent = "\u25CB Sin se\xF1al";
    el.title = `Sin se\xF1al: el \xFAltimo intercambio real fue ${rel || "en fecha desconocida"}. La presencia se deriva del tr\xE1fico de sincronizaci\xF3n, no de latidos.`;
    el.setAttribute("aria-label", `Sin se\xF1al, \xFAltimo intercambio ${rel || "desconocido"}`);
  }
}
function formatActivityTime(iso) {
  return new Date(iso).toLocaleString("es-ES", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });
}
function getActionLabel(action) {
  return {
    "upload": "subio archivos en",
    "delete": "elimino",
    "mkdir": "creo carpeta en",
    "move": "movio",
    "download": "descargo de",
    // 22-02/22-03 activity vocabulary (D-12): the widget consumes the
    // existing log, so these actions need Spanish labels, not raw keys.
    "sync_push_started": "empez\xF3 a enviar cambios en",
    "sync_push_received": "recibi\xF3 cambios en",
    "sync_push_failed": "no pudo enviar cambios en",
    "sync_pull_started": "empez\xF3 a actualizar",
    "sync_pull_received": "sirvi\xF3 cambios de",
    "sync_pull_failed": "no pudo actualizar",
    "sync_push_skipped": "omiti\xF3 un cambio excluido en",
    "auto_sync_applied": "aplic\xF3 autom\xE1ticamente (auto-sync) en",
    // 22.10-05 (F-18/D-16): background-pull collaborator events need
    // Spanish labels, not raw keys, like the 22-02/22-03 vocabulary.
    "changes_published": "public\xF3 nuevos cambios en",
    "sync_completed": "complet\xF3 la sincronizaci\xF3n de",
    "exclusion_created": "rechaz\xF3 definitivamente en",
    "exclusion_reverted": "reincluy\xF3 en",
    "permanent_refusal": "rechaz\xF3 definitivamente en revisi\xF3n",
    "accepted": "acept\xF3 un cambio en",
    "rejected": "rechaz\xF3 un cambio en"
  }[action] || action;
}
function getActionIcon(action) {
  const icons = {
    upload: `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="17 8 12 3 7 8"/><line x1="12" y1="3" x2="12" y2="15"/></svg>`,
    delete: `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/></svg>`,
    mkdir: `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>`,
    move: `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><polyline points="17 1 21 5 17 9"/><path d="M3 11V9a4 4 0 0 1 4-4h14"/><polyline points="7 23 3 19 7 15"/><path d="M21 13v2a4 4 0 0 1-4 4H3"/></svg>`,
    download: `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>`
  };
  return icons[action] || `<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="12" cy="12" r="10"/></svg>`;
}
async function activityMarkSeen(id) {
  try {
    const response = await apiRaw("/api/activity", { method: "POST", body: JSON.stringify({ activity_ids: [id] }) });
    const data = await response.json();
    updateActivityBadge(data.unread);
    const item = document.querySelector(`.activity-item[onclick*="${id}"]`);
    if (item) item.classList.remove("activity-item-new");
  } catch (e) {
  }
}
async function activityMarkAllSeen() {
  try {
    const response = await apiRaw("/api/activity", { method: "POST", body: JSON.stringify({ all: true }) });
    if (!response.ok) return false;
    const data = await response.json();
    updateActivityBadge(data.unread);
    document.querySelectorAll(".activity-item-new").forEach((el) => el.classList.remove("activity-item-new"));
    return true;
  } catch (e) {
    return false;
  }
}
var alertsPanelOffset = 0;
var alertsPanelFilter = "";
var alertsPanelUserId = null;
var ALERTS_LAST_READ_KEY = "espejosync_alerts_last_read";
function alertsLastReadAt() {
  try {
    const n = Number(localStorage.getItem(ALERTS_LAST_READ_KEY));
    return Number.isFinite(n) && n > 0 ? n : 0;
  } catch (e) {
    return 0;
  }
}
async function markAlertsAsRead() {
  const ok = await activityMarkAllSeen();
  if (!ok) {
    showToast("No se pudieron marcar las alertas como le\xEDdas", "error");
    return;
  }
  try {
    localStorage.setItem(ALERTS_LAST_READ_KEY, String(Date.now()));
  } catch (e) {
  }
  showToast("Alertas marcadas como le\xEDdas", "info");
  loadAlertsPanelPage();
}
function ensureAlertsMarkReadButton(panel) {
  if (!panel || document.getElementById("alerts-mark-read-btn")) return;
  const toolbar = panel.querySelector(".alerts-panel-toolbar");
  if (!toolbar) return;
  const btn = document.createElement("button");
  btn.type = "button";
  btn.id = "alerts-mark-read-btn";
  btn.className = "btn btn-secondary btn-sm ml-auto";
  btn.textContent = "Marcar como le\xEDdo";
  btn.title = "Marca como le\xEDdas las alertas visibles solo en este navegador";
  btn.setAttribute("aria-label", "Marcar alertas como le\xEDdas en este navegador");
  btn.addEventListener("click", markAlertsAsRead);
  toolbar.appendChild(btn);
}
function openAlertsPanel(triggerId) {
  const panel = document.getElementById("alerts-panel-modal");
  const btn = document.getElementById("btn-alertas");
  if (!panel || !btn) return;
  panel.dataset.triggerId = triggerId || btn.id;
  panel.classList.remove("hidden");
  bindDialogClose("alerts-panel-modal", handleAlertsPanelClose);
  ensureAlertsMarkReadButton(panel);
  if (!panel.open) panel.showModal();
  const filterSelect = document.getElementById("alerts-type-filter");
  if (filterSelect) filterSelect.value = alertsPanelFilter;
  alertsPanelOffset = 0;
  loadAlertsPanelPage(0);
  const closeBtn = panel.querySelector('[data-action="act_124"]');
  if (closeBtn) closeBtn.focus();
}
function closeAlertsPanel() {
  const panel = document.getElementById("alerts-panel-modal");
  if (panel && panel.open) panel.close();
}
function handleAlertsPanelClose() {
  const panel = document.getElementById("alerts-panel-modal");
  if (!panel) return;
  panel.classList.add("hidden");
  alertsPanelUserId = null;
  const title = document.getElementById("alerts-panel-modal-title");
  if (title) title.textContent = "Alertas";
  const triggerId = panel.dataset.triggerId;
  if (triggerId) {
    const trigger = document.getElementById(triggerId);
    if (trigger) trigger.focus();
  }
}
function openContactAlerts(remoteUserId, btn) {
  if (!remoteUserId) {
    console.warn("Contacto sin remote_user_id; no se abre el panel de alertas");
    return;
  }
  if (btn) {
    const card = btn ? btn.closest(".contact-card, .connection-card") : null;
    const nameInput = card ? card.querySelector(".contact-name-input") : null;
    const name = nameInput ? nameInput.value : "contacto";
    const title = document.getElementById("alerts-panel-modal-title");
    alertsPanelFilter = "";
    const panelSelect = document.getElementById("alerts-type-filter");
    const settingsSelect = document.getElementById("settings-alerts-filter");
    if (panelSelect && panelSelect.value !== "") panelSelect.value = "";
    if (settingsSelect && settingsSelect.value !== "") settingsSelect.value = "";
    alertsPanelUserId = remoteUserId;
    openAlertsPanel(btn.id);
    if (title) title.textContent = `Actividad de ${name}`;
  }
}
var ALERTS_PAGE_SIZE = 200;
async function loadAlertsPanelPage() {
  const list = document.getElementById("alerts-panel-list");
  if (!list) return;
  let url = `/api/activity?limit=${ALERTS_PAGE_SIZE}&offset=0`;
  if (alertsPanelFilter) url += `&type=${encodeURIComponent(alertsPanelFilter)}`;
  if (alertsPanelUserId != null) url += `&user_id=${encodeURIComponent(alertsPanelUserId)}`;
  list.innerHTML = renderSkeletonList(5);
  try {
    const resp = await apiRaw(url);
    if (!resp || !resp.ok) throw new Error("HTTP " + (resp ? resp.status : "sin respuesta"));
    const data = await resp.json().catch(() => ({}));
    const all = Array.isArray(data.activities) ? data.activities : [];
    const activities = alertsPanelUserId != null ? all.filter((a) => Number(a.user_id) === Number(alertsPanelUserId)) : all;
    const lastRead = alertsLastReadAt();
    let locallyRead = 0;
    const shownActivities = activities.map((a) => {
      const t = a && a.created_at ? Date.parse(a.created_at) : NaN;
      if (lastRead && !Number.isNaN(t) && t <= lastRead) {
        locallyRead++;
        return { ...a, is_new: false };
      }
      return a;
    });
    let expiredHtml = "";
    let expiredCount = 0;
    if (alertsPanelUserId == null) {
      try {
        const parkingResp = await apiRaw("/api/parking?view=alerts");
        if (parkingResp && parkingResp.ok) {
          const parkingData = await parkingResp.json().catch(() => ({}));
          const entries = Array.isArray(parkingData) ? parkingData : Array.isArray(parkingData.entries) ? parkingData.entries : [];
          const expired = entries.filter((en) => en && en.state === "expired");
          expiredCount = expired.length;
          expiredHtml = expired.map(expiredParkingAlertHtml).join("");
        } else {
          console.warn("[loadAlertsPanelPage] parking alerts unavailable", parkingResp && parkingResp.status);
        }
      } catch (pe) {
        console.warn("[loadAlertsPanelPage] parking alerts failed", pe);
      }
    }
    const activityHtml = shownActivities.length ? shownActivities.map(activityAlertHtml).join("") : "";
    list.innerHTML = expiredHtml + activityHtml || alertsEmptyHtml(alertsPanelUserId != null, alertsPanelOffset === 0);
    const info = document.getElementById("alerts-panel-page-info");
    if (info) {
      info.textContent = alertsPageInfoLabel(shownActivities.length, all.length) + (locallyRead ? ` \xB7 ${locallyRead} marcada(s) aqu\xED` : "") + (expiredCount ? ` \xB7 ${expiredCount} expirada(s) en la cola del custodio` : "");
    }
    updateActivityBadge(data && data.unread || 0);
  } catch (e) {
    console.warn("[loadAlertsPanelPage]", e);
    list.innerHTML = renderEmptyState({
      message: "No se pudieron cargar las alertas",
      hint: "Comprueba la conexi\xF3n y vuelve a intentarlo.",
      action: { variant: "outline", dataAction: "alerts-retry", text: "Reintentar" }
    });
  }
}
function applyAlertsFilter() {
  const filterSelect = document.getElementById("alerts-type-filter");
  if (!filterSelect) return;
  alertsPanelFilter = filterSelect.value;
  alertsPanelOffset = 0;
  loadAlertsPanelPage(0);
}
function changeAlertsFilter(value) {
  alertsPanelFilter = value || "";
  alertsPanelOffset = 0;
  const panelSelect = document.getElementById("alerts-type-filter");
  const settingsSelect = document.getElementById("settings-alerts-filter");
  if (panelSelect && panelSelect.value !== alertsPanelFilter) panelSelect.value = alertsPanelFilter;
  if (settingsSelect && settingsSelect.value !== alertsPanelFilter) settingsSelect.value = alertsPanelFilter;
  const panel = document.getElementById("alerts-panel-modal");
  if (panel && !panel.classList.contains("hidden")) {
    loadAlertsPanelPage(0);
  }
}

// web/static/features/ui/app-modals.js
var import_qrcode = __toESM(require_browser(), 1);
function resolveDeps4(deps) {
  return Object.assign({
    getCurrentUser: () => currentUser,
    trapFocus,
    fetchIdentity,
    getCurrentProject: () => currentProject,
    resetInviteKnownMember,
    refreshProjectStorageSuggestions,
    escapeHtml,
    releaseFocusTrap
  }, deps);
}
function bindDialogClose(panelId, onClose) {
  const panel = document.getElementById(panelId);
  if (!panel) return;
  panel.addEventListener("cancel", onClose);
  panel.addEventListener("close", onClose);
  if ("closedby" in panel) panel.setAttribute("closedby", "any");
  panel.addEventListener("click", handleDialogBackdropClick);
}
function handleDialogBackdropClick(e) {
  if (e.target === this && this.open) this.close();
}
function toggleMobileUserMenu() {
  const menu = document.getElementById("mobile-user-menu");
  if (!menu) return;
  const avatar = document.getElementById("user-avatar");
  const name = document.getElementById("user-name");
  document.getElementById("mobile-user-menu-avatar").textContent = avatar.textContent;
  document.getElementById("mobile-user-menu-name").textContent = name.textContent;
  if (menu.open) {
    closeMobileUserMenu();
    return;
  }
  menu.classList.remove("hidden");
  bindDialogClose("mobile-user-menu", handleMobileUserMenuClose);
  menu.showModal();
  menu.querySelector("button")?.focus();
}
function closeMobileUserMenu() {
  const menu = document.getElementById("mobile-user-menu");
  if (menu && menu.open) menu.close();
}
function handleMobileUserMenuClose() {
  const menu = document.getElementById("mobile-user-menu");
  const overlay = document.getElementById("mobile-user-menu-overlay");
  if (menu) menu.classList.add("hidden");
  if (overlay) overlay.classList.add("hidden");
}
function showProfileModal(deps) {
  deps = resolveDeps4(deps);
  if (typeof deps.getCurrentUser !== "function" || typeof deps.trapFocus !== "function" || typeof deps.fetchIdentity !== "function") {
    throw new TypeError("showProfileModal requires a complete modals deps bag (getCurrentUser, trapFocus, fetchIdentity)");
  }
  const currentUser3 = deps.getCurrentUser();
  document.getElementById("profile-name").value = currentUser3 ? currentUser3.display_name || currentUser3.username : "";
  const modal = document.getElementById("profile-modal");
  const trigger = document.activeElement;
  if (trigger && trigger.id) modal.querySelector(".modal-content").dataset.triggerId = trigger.id;
  modal.classList.add("active");
  deps.trapFocus(modal);
  document.getElementById("profile-name").focus();
  deps.fetchIdentity().then((identity) => {
    const tokenEl = document.getElementById("profile-identity-token");
    if (tokenEl) tokenEl.value = identity && identity.user_id ? identity.user_id : "";
  });
}
function getCurrentUserName(deps) {
  deps = resolveDeps4(deps);
  const currentUser3 = deps.getCurrentUser ? deps.getCurrentUser() : null;
  return currentUser3 ? currentUser3.display_name || currentUser3.username : "";
}
function showCreateProjectModal(deps) {
  deps = resolveDeps4(deps);
  if (typeof deps.trapFocus !== "function" || typeof deps.refreshProjectStorageSuggestions !== "function") {
    throw new TypeError("showCreateProjectModal requires a complete modals deps bag (trapFocus, refreshProjectStorageSuggestions)");
  }
  const modal = document.getElementById("create-project-modal");
  const trigger = document.activeElement;
  if (trigger && trigger.id) modal.querySelector(".modal-content").dataset.triggerId = trigger.id;
  modal.classList.add("active");
  deps.trapFocus(modal);
  document.getElementById("project-storage").value = "";
  setupProjectStoragePicker(deps);
  document.getElementById("project-name").focus();
}
var projectStorageBrowseT = null;
function setupProjectStoragePicker(deps) {
  deps = resolveDeps4(deps);
  if (typeof deps.refreshProjectStorageSuggestions !== "function") {
    throw new TypeError("setupProjectStoragePicker requires a complete modals deps bag (refreshProjectStorageSuggestions)");
  }
  const input = document.getElementById("project-storage");
  if (!input || input.dataset.pickerWired) return;
  input.dataset.pickerWired = "1";
  input.addEventListener("input", () => {
    clearTimeout(projectStorageBrowseT);
    projectStorageBrowseT = setTimeout(deps.refreshProjectStorageSuggestions, 180);
  });
  markProjectStorageExists(null);
}
function markProjectStorageExists(state) {
  const mark = document.getElementById("project-storage-mark");
  if (!mark) return;
  if (state === null) {
    mark.textContent = "";
    return;
  }
  if (state) {
    mark.textContent = "\u2713 existe";
    mark.style.color = "var(--success,#059669)";
  } else {
    mark.textContent = "Esa ruta no existe en este equipo. Elige una sugerencia de la lista.";
    mark.style.color = "var(--error,#ef4444)";
  }
}
function showServerShareModal(deps) {
  deps = resolveDeps4(deps);
  if (typeof deps.trapFocus !== "function") {
    throw new TypeError("showServerShareModal requires a complete modals deps bag (trapFocus)");
  }
  const modal = document.getElementById("server-share-modal");
  if (!modal) return;
  const trigger = document.activeElement;
  if (trigger && trigger.id) modal.querySelector(".modal-content").dataset.triggerId = trigger.id;
  const optIn = document.getElementById("server-share-optin");
  const cta = document.getElementById("server-share-generate");
  const output = document.getElementById("server-share-output");
  const copyBtn = document.getElementById("server-share-copy");
  const link = document.getElementById("server-share-link");
  if (optIn) optIn.checked = false;
  if (cta) cta.disabled = true;
  if (output) output.style.display = "none";
  if (copyBtn) copyBtn.style.display = "none";
  if (link) link.value = "";
  modal.classList.add("active");
  deps.trapFocus(modal);
}
async function showInviteToProjectModal(deps) {
  deps = resolveDeps4(deps);
  if (typeof deps.getCurrentProject !== "function" || typeof deps.resetInviteKnownMember !== "function" || typeof deps.trapFocus !== "function") {
    throw new TypeError("showInviteToProjectModal requires a complete modals deps bag (getCurrentProject, resetInviteKnownMember, trapFocus)");
  }
  if (!deps.getCurrentProject()) return;
  deps.resetInviteKnownMember();
  document.getElementById("invite-folder").value = "/";
  const modal = document.getElementById("invite-project-modal");
  const trigger = document.activeElement;
  if (trigger && trigger.id) modal.querySelector(".modal-content").dataset.triggerId = trigger.id;
  modal.classList.add("active");
  deps.trapFocus(modal);
}
function renderInviteLinkModal(invite, deps) {
  deps = resolveDeps4(deps);
  if (typeof deps.trapFocus !== "function") {
    throw new TypeError("renderInviteLinkModal requires a complete modals deps bag (trapFocus)");
  }
  document.getElementById("invite-link-title").textContent = "Invitaci\xF3n Creada";
  document.getElementById("invite-link-msg").textContent = "Tu contacto no est\xE1 despierto, pero podr\xE1 acceder a tu proyecto cuando se despierte con este enlace.";
  const inviteLinkEl = document.getElementById("invite-link-url");
  const token = invite.token;
  const url = invite.custodian_url || invite.server_url;
  inviteLinkEl.value = url ? `${url}/join?join_token=${encodeURIComponent(token)}` : token;
  const qrWrap = document.getElementById("invite-qr-wrap");
  const qrHolder = document.getElementById("invite-qr");
  if (qrWrap && qrHolder) {
    const linkValue = inviteLinkEl.value;
    if (!linkValue) {
      qrWrap.hidden = true;
    } else {
      import_qrcode.default.toDataURL(linkValue, { width: 288, margin: 1 }).then((dataUrl) => {
        const img = document.createElement("img");
        img.src = dataUrl;
        img.alt = "C\xF3digo QR del enlace de invitaci\xF3n";
        img.width = 144;
        img.height = 144;
        qrHolder.replaceChildren(img);
        qrWrap.hidden = false;
      }).catch((err) => {
        console.warn("invite QR generation failed", err);
        qrWrap.hidden = true;
      });
    }
  }
  const inviteModal = document.getElementById("invite-link-modal");
  const inviteTrigger = document.activeElement;
  if (inviteTrigger && inviteTrigger.id && inviteModal) {
    const c = inviteModal.querySelector(".modal-content");
    if (c) c.dataset.triggerId = inviteTrigger.id;
  }
  if (inviteModal) {
    inviteModal.classList.add("active");
    deps.trapFocus(inviteModal);
  }
}
var RemotePurgeModal = {
  _resolve: null,
  _overlay: null,
  _deps: null,
  show(projectName, localPath, rows, deps) {
    deps = resolveDeps4(deps);
    if (typeof deps.trapFocus !== "function" || typeof deps.releaseFocusTrap !== "function" || typeof deps.escapeHtml !== "function") {
      throw new TypeError("RemotePurgeModal.show requires a complete modals deps bag (trapFocus, releaseFocusTrap, escapeHtml)");
    }
    return new Promise((resolve) => {
      if (this._overlay) this._dismiss(null);
      this._deps = deps;
      this._resolve = resolve;
      this._overlay = document.createElement("div");
      this._overlay.className = "modal";
      this._overlay.style.zIndex = "200";
      this._overlay.setAttribute("role", "dialog");
      this._overlay.setAttribute("aria-modal", "true");
      this._overlay.setAttribute("aria-labelledby", "purge-title");
      const details = [];
      if (rows) {
        if (rows.incoming_changes) details.push(rows.incoming_changes + " cambio(s) entrante(s)");
        if (rows.local_backups) details.push(rows.local_backups + " copia(s) de seguridad");
        if (rows.trash_items) details.push(rows.trash_items + " elemento(s) en la papelera");
        if (rows.pending_changes) details.push(rows.pending_changes + " cambio(s) pendiente(s) de enviar");
      }
      const content = document.createElement("div");
      content.className = "modal-content";
      content.innerHTML = `
                <h3 id="purge-title">Quitar "${deps.escapeHtml(projectName || "proyecto remoto")}"</h3>
                <p style="color:var(--text-secondary);margin:var(--space-4) 0;">
                    Se eliminar\xE1 todo el estado interno del proyecto${details.length ? ": " + deps.escapeHtml(details.join(", ")) : ""}.
                    Tambi\xE9n se borrar\xE1n las carpetas internas .espejosync y .pending.
                </p>
                ${localPath ? `<p style="color:var(--text-secondary);margin:0 0 var(--space-4);font-size:var(--fs-xs);">Carpeta local:<br><code>${deps.escapeHtml(localPath)}</code></p>` : ""}
                <div class="modal-actions" style="flex-direction:column;gap:var(--space-2);align-items:stretch;">
                    <button class="btn btn-secondary" data-scope="workspace">Quitar y conservar mis archivos</button>
                    ${localPath ? `<button class="btn btn-danger" data-scope="everything">Quitar y apartar tambi\xE9n la carpeta</button>` : ""}
                    <button class="btn btn-secondary" data-scope="">Cancelar</button>
                </div>
                ${localPath ? '<p style="color:var(--text-secondary);margin:var(--space-3) 0 0;font-size:var(--fs-xs);">La carpeta no se borra: se renombra junto a s\xED misma para que puedas recuperarla si te has equivocado.</p>' : ""}
            `;
      this._overlay.appendChild(content);
      this._overlay.addEventListener("click", (e) => {
        const btn = e.target.closest("[data-scope]");
        if (btn) {
          this._dismiss(btn.dataset.scope || null);
          return;
        }
        if (e.target === this._overlay) this._dismiss(null);
      });
      this._overlay.addEventListener("keydown", (e) => {
        if (e.key === "Escape") this._dismiss(null);
      });
      document.body.appendChild(this._overlay);
      requestAnimationFrame(() => {
        if (this._overlay) this._overlay.classList.add("active");
      });
      const first = this._overlay.querySelector("[data-scope]");
      if (first) first.focus();
      deps.trapFocus(this._overlay);
    });
  },
  _dismiss(scope) {
    if (!this._overlay && !this._resolve) return;
    const releaseFocusTrap3 = this._deps && this._deps.releaseFocusTrap;
    if (typeof releaseFocusTrap3 !== "function") {
      throw new TypeError("RemotePurgeModal._dismiss requires a complete modals deps bag (releaseFocusTrap)");
    }
    const resolve = this._resolve;
    if (this._overlay) {
      releaseFocusTrap3(this._overlay);
      this._overlay.classList.remove("active");
      const overlay = this._overlay;
      setTimeout(() => overlay.remove(), 150);
      this._overlay = null;
    }
    this._resolve = null;
    if (resolve) resolve(scope);
  }
};
var projectStorageBrowseCtl = null;
async function refreshProjectStorageSuggestions() {
  const input = document.getElementById("project-storage");
  const list = document.getElementById("project-storage-list");
  if (!input || !list) return;
  const value = input.value;
  if (projectStorageBrowseCtl) projectStorageBrowseCtl.abort();
  projectStorageBrowseCtl = new AbortController();
  try {
    const resp = await apiRaw("/api/browse?current=" + encodeURIComponent(value), { signal: projectStorageBrowseCtl.signal });
    if (!resp.ok) {
      markProjectStorageExists(false);
      return;
    }
    const data = await resp.json();
    list.innerHTML = (data.directories || []).map((d) => `<option value="${escapeHtml(d.path)}">`).join("");
    markProjectStorageExists(!!data.exists);
  } catch (e) {
    if (e && e.name === "AbortError") return;
    markProjectStorageExists(false);
  }
}

// web/static/features/sync/transfer-panel.js
var STATUS_LABELS = {
  subiendo: "subiendo",
  bajando: "bajando",
  reintentando: "reintentando",
  iniciando: "iniciando",
  completado: "completado",
  fallido: "fallido",
  // Estados terminales o sin bytes en vuelo: nunca se renderizan como
  // transferencia activa (subiendo/bajando). `parked`/`applied` no son
  // `completado`/`fallido` y no se confunden con ellos (INV-12).
  parked: "parked",
  applied: "applied",
  rejected: "rejected",
  expired: "expired",
  dismissed: "dismissed",
  idle: "idle",
  neutral: "sin estado"
};
var NEUTRAL_SPEED = "\u2014";
var PUSH_PHASE = "push";
var PULL_PHASE = "pull";
var FALLBACK_CAUSE = "No se pudo completar la transferencia.";
var CAUSE_MAX_LENGTH = 120;
var dismissed = /* @__PURE__ */ new Set();
function toFiniteNumber(value) {
  const n = Number(value);
  return Number.isFinite(n) && n > 0 ? n : 0;
}
function safeProjectName(raw, rpId) {
  let name = typeof raw === "string" ? raw.trim() : "";
  const fallback = "Proyecto " + rpId;
  if (!name) return fallback;
  const driveMatch = name.match(/[a-zA-Z]:[\\/]/);
  let pathStart = -1;
  if (driveMatch && typeof driveMatch.index === "number") pathStart = driveMatch.index;
  const uncIndex = name.indexOf("\\\\");
  if (pathStart < 0 && uncIndex >= 0) pathStart = uncIndex;
  if (pathStart < 0 && name.startsWith("/")) pathStart = 0;
  if (pathStart < 0) return name;
  let rest = name.slice(pathStart);
  rest = rest.replace(/\s*<\/[a-zA-Z][a-zA-Z0-9:-]*>\s*$/, "");
  let trimmed = rest.trim();
  if (/^[a-zA-Z]:[\\/]$/.test(trimmed)) return fallback;
  if (trimmed === "/" || trimmed === "\\") return fallback;
  if (trimmed === "\\\\") return fallback;
  let trimmedRest = trimmed.replace(/[\\/]+$/, "");
  if (!trimmedRest || /^[a-zA-Z]:$/.test(trimmedRest)) return fallback;
  const lastSeparator = Math.max(trimmedRest.lastIndexOf("/"), trimmedRest.lastIndexOf("\\"));
  let last = lastSeparator >= 0 ? trimmedRest.slice(lastSeparator + 1) : trimmedRest;
  last = last.trim().replace(/\s*<\/[a-zA-Z][a-zA-Z0-9:-]*>\s*$/, "").trim();
  if (!last) {
    const withoutTrailing = rest.trim();
    const sep = Math.max(withoutTrailing.lastIndexOf("/"), withoutTrailing.lastIndexOf("\\"));
    last = (sep >= 0 ? withoutTrailing.slice(0, sep) : withoutTrailing).trim();
    const previousSep = Math.max(last.lastIndexOf("/"), last.lastIndexOf("\\"));
    last = previousSep >= 0 ? last.slice(previousSep + 1) : last;
  }
  last = last.trim();
  return last || fallback;
}
function findProject(rpKey, projects) {
  const list = Array.isArray(projects) ? projects : [];
  for (const p of list) {
    if (!p) continue;
    if (p.project_id == null && String(p.id) === rpKey) return p;
  }
  for (const p of list) {
    if (!p) continue;
    if (String(p.id) === rpKey) return p;
    if (p.project_id != null && String(p.project_id) === rpKey) return p;
  }
  return null;
}
function projectNameFor(rpKey, projects) {
  const p = findProject(rpKey, projects);
  if (!p) return "Proyecto " + rpKey;
  return safeProjectName(p.project_name || p.name, rpKey);
}
function idIsDismissed(rpKey, rpId, dismissedSet) {
  if (!dismissedSet) return false;
  const has = typeof dismissedSet.has === "function" ? dismissedSet.has.bind(dismissedSet) : null;
  if (!has) return false;
  return has(rpKey) || has(rpId) || has(String(rpKey));
}
function result(status, cause = "") {
  return { status, cause: typeof cause === "string" ? cause : String(cause || "") };
}
function activityList(activity) {
  return Array.isArray(activity) ? activity.filter(Boolean) : [];
}
function activityType(entry) {
  const raw = entry?.action ?? entry?.type ?? "";
  return typeof raw === "string" ? raw : String(raw || "");
}
function detailsText(entryOrDetails) {
  const raw = typeof entryOrDetails === "object" && entryOrDetails !== null ? entryOrDetails.details ?? entryOrDetails.detail ?? entryOrDetails.message ?? "" : entryOrDetails;
  if (raw == null) return "";
  if (typeof raw === "string") return raw;
  if (typeof raw === "number" || typeof raw === "boolean") return String(raw);
  return "";
}
function createdAtMs(entry) {
  const raw = entry?.created_at ?? entry?.createdAt ?? entry?.created ?? entry?.timestamp ?? "";
  if (raw == null || raw === "") return 0;
  if (typeof raw === "number") return Number.isFinite(raw) ? raw : 0;
  if (typeof raw === "object" && typeof raw.getTime === "function") {
    const value = raw.getTime();
    return Number.isFinite(value) ? value : 0;
  }
  const ms = Date.parse(String(raw));
  return Number.isFinite(ms) ? ms : 0;
}
function latestMatching(activity, types) {
  let best = null;
  let bestAt = -1;
  for (const entry of activityList(activity)) {
    if (!types.includes(activityType(entry))) continue;
    const at = createdAtMs(entry);
    if (!best || at >= bestAt) {
      best = entry;
      bestAt = at;
    }
  }
  return best;
}
function errorText(value) {
  if (!value) return "";
  if (value === true) return "";
  if (typeof value === "string") return value;
  if (value instanceof Error) return value.message || "";
  if (typeof value === "object") {
    const raw = value.message ?? value.error ?? value.details ?? value.cause ?? "";
    if (typeof raw === "string") return raw;
    if (raw instanceof Error) return raw.message || "";
    return "";
  }
  return String(value);
}
function actionResultError(actionResult) {
  if (!actionResult || typeof actionResult !== "object" || !actionResult.error) return "";
  if (actionResult.error === true) {
    return errorText(actionResult.message || actionResult.cause || actionResult.details || actionResult.errorMessage || "");
  }
  return errorText(actionResult.error);
}
function hasPositiveAck(actionResult, numeric2xxMeansCompletion = false) {
  if (actionResult === true) return true;
  if (!actionResult || typeof actionResult !== "object") return false;
  if (actionResult.error) return false;
  if (actionResult.ok === true) return true;
  if (actionResult.success === true) return true;
  if (actionResult.ack === true) return true;
  if (actionResult.acknowledged === true) return true;
  if (!numeric2xxMeansCompletion) return false;
  const httpStatus = Number(
    actionResult.status ?? actionResult.statusCode ?? actionResult.httpStatus ?? actionResult.responseStatus ?? 0
  );
  return Number.isFinite(httpStatus) && httpStatus >= 200 && httpStatus < 300;
}
function resultAtMs(actionResult) {
  if (!actionResult || typeof actionResult !== "object") return null;
  const at = createdAtMs(actionResult);
  return at > 0 ? at : null;
}
function successTypes(phase) {
  const names = phaseNames(phase);
  return names ? names.success : [];
}
function latestFailure(activity, phase) {
  if (phase) {
    const names = phaseNames(phase);
    if (!names) return null;
    return latestMatching(activity, [names.failed]);
  }
  return latestMatching(activity, ["sync_push_failed", "sync_pull_failed"]);
}
function latestSuccessAtMs(activity, phase) {
  let best = null;
  for (const type of successTypes(phase)) {
    const entry = latestMatching(activity, [type]);
    if (!entry) continue;
    const at = createdAtMs(entry);
    if (best === null || at > best) best = at;
  }
  return best;
}
function hasContradictingFailure(activity, phase, evidenceAtMs) {
  const failed = latestFailure(activity, phase);
  if (!failed) return false;
  const failedAt = createdAtMs(failed);
  const evidenceAt = evidenceAtMs ?? -1;
  return failedAt > evidenceAt;
}
var KNOWN_ABBREVIATIONS = /* @__PURE__ */ new Set([
  "etc",
  "ej",
  "p.ej",
  "pej",
  "p",
  "sr",
  "sra",
  "srta",
  "dr",
  "dra",
  "vs",
  "cf",
  "i.e",
  "e.g",
  "pag",
  "p\xE1g",
  "n\xFAm",
  "num",
  "art",
  "vol",
  "cap",
  "fig",
  "tel",
  "aprox",
  "no",
  "sig",
  "ant",
  "izq",
  "der"
]);
function tokenBeforePeriod(text, index) {
  const before = text.slice(0, index);
  const match = before.match(/([\p{L}\p{N}_.-]+)$/u);
  return match ? match[1].toLowerCase() : "";
}
function canEndSentence(text, index, punctuation) {
  const next = text[index + 1];
  if (next !== void 0 && !/\s/.test(next)) return false;
  if (punctuation !== ".") return true;
  const token = tokenBeforePeriod(text, index);
  if (KNOWN_ABBREVIATIONS.has(token)) return false;
  if (KNOWN_ABBREVIATIONS.has(token.replace(/^\.+/, ""))) return false;
  if (KNOWN_ABBREVIATIONS.has(token.replace(/\.+$/, ""))) return false;
  return true;
}
function firstSentenceBoundary(text) {
  for (let i = 0; i < text.length; i++) {
    const punctuation = text[i];
    if (punctuation !== "." && punctuation !== "!" && punctuation !== "?") continue;
    if (!canEndSentence(text, i, punctuation)) continue;
    return i + 1;
  }
  return -1;
}
function shortCause(raw, fallback = FALLBACK_CAUSE) {
  let text = typeof raw === "string" ? raw : detailsText(raw);
  if (!text && raw && typeof raw === "object") text = errorText(raw);
  if (!text || !text.trim()) return fallback;
  let phrase = text.replace(/\s+/g, " ").trim();
  phrase = phrase.replace(
    /^(Descarga de cambios fallida|Descarga de cambios fallido|Envío de cambios fallido|Envío de cambios fallida|Descarga fallida|Envío fallido|Error al actualizar|Error al enviar|Error de conexión)\s*:\s*/i,
    ""
  );
  phrase = phrase.trim();
  if (!phrase) return fallback;
  const boundary = firstSentenceBoundary(phrase);
  if (boundary > 0) phrase = phrase.slice(0, boundary).trim();
  if (!phrase) return fallback;
  if (phrase.length > CAUSE_MAX_LENGTH) {
    let clipped = phrase.slice(0, CAUSE_MAX_LENGTH - 1);
    const lastSpace = clipped.lastIndexOf(" ");
    if (lastSpace > 40) clipped = clipped.slice(0, lastSpace);
    phrase = clipped.trimEnd() + "\u2026";
  }
  return phrase || fallback;
}
function phaseNames(phase) {
  if (phase === PUSH_PHASE) {
    return {
      started: "sync_push_started",
      failed: "sync_push_failed",
      success: ["sync_push_received", "sync_push_success", "sync_push_completed"]
    };
  }
  if (phase === PULL_PHASE) {
    return {
      started: "sync_pull_started",
      failed: "sync_pull_failed",
      // 24.15-05 (G-24.15-3b): a background pull's durable success is
      // sync_completed (written with the project name as path by
      // logPullSyncEvents), so it must count as pull success here.
      success: ["sync_pull_received", "sync_pull_success", "sync_pull_completed", "sync_completed"]
    };
  }
  return null;
}
function hasStartedSuccessEvidence(activity, phase) {
  const names = phaseNames(phase);
  if (!names) return false;
  const started = latestMatching(activity, [names.started]);
  const success = latestMatching(activity, names.success);
  if (!started || !success) return false;
  return createdAtMs(success) > createdAtMs(started);
}
function reintentandoEvidence(activity, phase) {
  const names = phaseNames(phase);
  if (!names) return null;
  const started = latestMatching(activity, [names.started]);
  const failed = latestMatching(activity, [names.failed]);
  if (!started || !failed) return null;
  if (!(createdAtMs(started) > createdAtMs(failed))) return null;
  return { started, failed, cause: shortCause(detailsText(failed)) };
}
function failedEvidence(activity, phase) {
  const names = phaseNames(phase);
  if (!names) return null;
  const failed = latestMatching(activity, [names.failed]);
  if (!failed) return null;
  const started = latestMatching(activity, [names.started]);
  const startedAt = started ? createdAtMs(started) : -1;
  const failedAt = createdAtMs(failed);
  if (started && startedAt > failedAt) return null;
  const success = latestMatching(activity, names.success);
  if (success && createdAtMs(success) > failedAt) return null;
  return { failed, cause: shortCause(detailsText(failed)) };
}
function activityForRp(activity, rpKey, projectName) {
  if (!activity) return [];
  const key = String(rpKey);
  if (Array.isArray(activity)) {
    const list = activity.filter(Boolean);
    if (list.length === 0) return [];
    const explicitlyScoped = list.filter((entry) => hasExplicitRpMatch(entry, key));
    if (explicitlyScoped.length > 0) return explicitlyScoped;
    const hasScopeFields = list.some((entry) => hasAnyScopeField(entry));
    if (!hasScopeFields) return list;
    if (!projectName) return [];
    return list.filter((entry) => {
      if (typeof entry.path === "string" && entry.path.length > 0) return entry.path === projectName;
      if (typeof entry.project_name === "string" && entry.project_name.length > 0) return entry.project_name === projectName;
      return false;
    });
  }
  if (typeof activity === "object") {
    const scoped = activity[key] ?? activity[rpKey];
    return Array.isArray(scoped) ? scoped.filter(Boolean) : [];
  }
  return [];
}
function hasExplicitRpMatch(entry, key) {
  const fields = ["rpID", "rpId", "rp_id", "remote_project_id", "project_id", "remoteProjectId"];
  for (const field of fields) {
    const value = entry?.[field];
    if (value != null && String(value) === key) return true;
  }
  return false;
}
function hasAnyScopeField(entry) {
  if (!entry) return false;
  const fields = ["rpID", "rpId", "rp_id", "remote_project_id", "project_id", "remoteProjectId"];
  for (const field of fields) {
    if (entry[field] != null) return true;
  }
  return Boolean(entry.path || entry.project_name);
}
function resolveRowStatus(status, activity, actionResult) {
  if (status === "subiendo") return result("subiendo");
  if (status === "bajando") return result("bajando");
  if (status === "reintentando") {
    return result("reintentando", shortCause(actionResultError(actionResult), FALLBACK_CAUSE));
  }
  if (status === "completado") return result("completado");
  if (status === "fallido") return result("fallido", shortCause(actionResultError(actionResult), FALLBACK_CAUSE));
  if (status === "neutral") return result("neutral");
  if (status === "iniciando") return result("iniciando");
  if (status === "parked") return result("parked");
  if (status === "applied") return result("applied");
  if (status === "rejected") return result("rejected");
  if (status === "expired") return result("expired");
  if (status === "dismissed") return result("dismissed");
  if (status === "idle") return result("idle");
  const st = status && typeof status === "object" ? status : { phase: status };
  const phase = st.phase;
  const phaseSupported2 = phase === PUSH_PHASE || phase === PULL_PHASE;
  const phaseExplicitlyUnsupported = phase != null && phase !== "" && !phaseSupported2;
  const relevantActivity = activityList(activity);
  const TERMINAL_STATUSES = /* @__PURE__ */ new Set([
    "iniciando",
    "parked",
    "applied",
    "rejected",
    "expired",
    "dismissed",
    "idle"
  ]);
  if (typeof st.status === "string" && TERMINAL_STATUSES.has(st.status)) return result(st.status);
  if (phaseExplicitlyUnsupported) return result("neutral");
  if (st.active === true) {
    if (!phaseSupported2) return result("neutral");
    const retry = reintentandoEvidence(relevantActivity, phase);
    if (retry) return result("reintentando", retry.cause);
    const failed = failedEvidence(relevantActivity, phase);
    if (failed) return result("fallido", failed.cause);
    return result(phase === PUSH_PHASE ? "subiendo" : "bajando");
  }
  if (st.active === false) {
    const phaseForEvidence = phaseSupported2 ? phase : null;
    if (st.resolvedStatus === "completado" || st.resolvedStatus === "fallido" || st.resolvedStatus === "neutral" || st.resolvedStatus === "reintentando") {
      if (st.resolvedStatus === "fallido") {
        return result("fallido", transferFailureCause(st, actionResult));
      }
      if (st.resolvedStatus === "reintentando") {
        const retry = phaseForEvidence ? reintentandoEvidence(relevantActivity, phaseForEvidence) : null;
        return result("reintentando", retry ? retry.cause : shortCause(actionResultError(actionResult), ""));
      }
      return result(st.resolvedStatus);
    }
    const resultPositiveAck = hasPositiveAck(
      actionResult,
      Boolean(actionResult && typeof actionResult === "object" && actionResult.numeric2xxMeansCompletion === true)
    );
    const ackAtMs = resultAtMs(actionResult);
    const successAtMs = phaseForEvidence ? latestSuccessAtMs(relevantActivity, phaseForEvidence) : null;
    if (resultPositiveAck && !hasContradictingFailure(relevantActivity, phaseForEvidence, ackAtMs)) {
      return result("completado");
    }
    const anySuccess = latestSuccessAnyPhase(relevantActivity);
    if (anySuccess) {
      const anyFailure = latestFailureAnyPhase(relevantActivity);
      if (!anyFailure) return result("completado");
      const successAt = createdAtMs(anySuccess);
      const failedAt = createdAtMs(anyFailure.failed);
      if (successAt > 0 && failedAt > 0 && successAt > failedAt) return result("completado");
    }
    if (phaseForEvidence && hasStartedSuccessEvidence(relevantActivity, phaseForEvidence)) {
      if (!hasContradictingFailure(relevantActivity, phaseForEvidence, successAtMs)) {
        return result("completado");
      }
    }
    if (phaseForEvidence) {
      const retry = reintentandoEvidence(relevantActivity, phaseForEvidence);
      if (retry) return result("reintentando", retry.cause);
      const failed = failedEvidence(relevantActivity, phaseForEvidence);
      if (failed) return result("fallido", failed.cause);
    } else {
      const failed = latestFailureAnyPhase(relevantActivity);
      if (failed) {
        const success = latestSuccessAnyPhase(relevantActivity);
        if (success) {
          const failedAt = createdAtMs(failed.failed);
          const successAt = createdAtMs(success);
          if (failedAt > 0 && successAt > 0) {
            if (successAt > failedAt) return result("completado");
          } else {
            return result("neutral");
          }
        }
        return result("fallido", failed.cause);
      }
    }
    return result("fallido", transferFailureCause(st, actionResult));
  }
  if (actionResult && actionResult.error && st.active !== false) {
    return result("fallido", transferFailureCause(st, actionResult));
  }
  return result("neutral");
}
function actionResultCause(actionResult) {
  if (!actionResult || typeof actionResult !== "object") return FALLBACK_CAUSE;
  const raw = actionResultError(actionResult) || actionResult.message || actionResult.cause || actionResult.details || actionResult.errorMessage || "";
  return shortCause(raw, FALLBACK_CAUSE);
}
function statusPayloadCause(status) {
  if (!status || typeof status !== "object") return "";
  const raw = status.cause ?? status.error ?? status.message ?? status.reason ?? status.detail ?? status.details ?? "";
  if (typeof raw === "boolean" || typeof raw === "number") return "";
  return shortCause(raw, "");
}
function transferFailureCause(status, actionResult) {
  return shortCause(statusPayloadCause(status) || actionResultCause(actionResult), FALLBACK_CAUSE);
}
function latestFailureAnyPhase(activity) {
  const failed = latestMatching(activity, ["sync_push_failed", "sync_pull_failed"]);
  if (!failed) return null;
  return { failed, cause: shortCause(detailsText(failed)) };
}
function latestSuccessAnyPhase(activity) {
  return latestMatching(activity, [
    "sync_push_received",
    "sync_push_success",
    "sync_push_completed",
    "sync_pull_received",
    "sync_pull_success",
    "sync_pull_completed",
    "sync_completed"
  ]);
}
function buildTransferRows(state, projects, activity, dismissedSet) {
  const source = state && typeof state === "object" ? state : {};
  const rows = [];
  const hidden = dismissedSet === void 0 ? dismissed : dismissedSet;
  const rpIdsWithCompound = /* @__PURE__ */ new Set();
  const rpIdsWithActive = /* @__PURE__ */ new Set();
  for (const [k, v] of Object.entries(source)) {
    if (!v || typeof v !== "object") continue;
    const p = parseTransferStoreKey(k);
    if (k.includes("|")) rpIdsWithCompound.add(p.rpId);
    if (v.active === true) rpIdsWithActive.add(p.rpId);
  }
  for (const [rpKey, st] of Object.entries(source)) {
    if (!st) continue;
    if (idIsDismissed(rpKey, /^\d+$/.test(rpKey) ? Number(rpKey) : rpKey, hidden)) continue;
    const parsed = parseTransferStoreKey(rpKey);
    if (!rpKey.includes("|") && st.anchor === true && rpIdsWithCompound.has(parsed.rpId)) continue;
    const rpId = /^\d+$/.test(parsed.rpId) ? Number(parsed.rpId) : parsed.rpId;
    const src = parsed.source || st.source || "";
    const dirRaw = parsed.direction || st.direction || "";
    const sessionID = parsed.session_id || st.session_id || "";
    let phase = st.phase;
    if (!phase && dirRaw === "upload") phase = PUSH_PHASE;
    else if (!phase && dirRaw === "download") phase = PULL_PHASE;
    if (dirRaw === "push" || dirRaw === "upload") phase = PUSH_PHASE;
    else if (dirRaw === "pull" || dirRaw === "download") phase = PULL_PHASE;
    let direction = "neutral";
    if (phase === PUSH_PHASE) direction = "subiendo";
    else if (phase === PULL_PHASE) direction = "bajando";
    const bytes = toFiniteNumber(st.bytes);
    const total = toFiniteNumber(st.total);
    const pct = total > 0 ? Math.max(0, Math.min(100, Math.round(bytes * 100 / total))) : null;
    const name = st.project_name || projectNameFor(parsed.rpId, projects) || "";
    const scopedActivity = activityForRp(activity, parsed.rpId, name);
    const actionResult = st.actionResult || st.action_result || null;
    const resolved = resolveRowStatus(st, scopedActivity, actionResult);
    if (st.active === false && st.resolvedStatus === "completado") continue;
    if (rpKey.includes("|") && st.active !== true && rpIdsWithActive.has(parsed.rpId) && resolved.status !== "fallido" && resolved.status !== "reintentando") continue;
    const renderedStatus = resolved.status;
    const renderedCause = resolved.cause;
    const isActive = st.active === true;
    const NON_BYTE_STATUSES = /* @__PURE__ */ new Set([
      "parked",
      "applied",
      "rejected",
      "expired",
      "completado",
      "fallido",
      "dismissed",
      "idle"
    ]);
    const activeByteTransfer = isActive && phaseSupported(phase) && !NON_BYTE_STATUSES.has(renderedStatus);
    if (st.idle === true && st.active !== true && !phase && !(bytes > 0) && !(total > 0)) continue;
    rows.push({
      id: rpKey,
      rpId,
      name,
      source: src,
      direction,
      // 'subiendo' | 'bajando' | 'neutral'; dirección cruda en session metadata no se inventa
      session_id: sessionID,
      transport: st.transport || "",
      project_name: name,
      origin: st.origin || "",
      destination: st.destination || "",
      server: st.server || "",
      kind: st.kind || "",
      staged: Boolean(st.staged),
      parked: Boolean(st.parked),
      real_ack: Boolean(st.real_ack),
      bytes,
      total,
      pct,
      speed: activeByteTransfer ? sampleTransferSpeed(rpKey, st) : NEUTRAL_SPEED,
      status: renderedStatus,
      cause: renderedCause,
      phase: phaseSupported(phase) ? phase : null,
      active: isActive
    });
  }
  return rows;
}
function phaseSupported(phase) {
  return phase === PUSH_PHASE || phase === PULL_PHASE;
}
function parseTransferStoreKey(key) {
  const parts = String(key).split("|");
  return {
    rpId: parts[0],
    source: parts[1] || "",
    direction: parts[2] || "",
    session_id: parts[3] || ""
  };
}
function sourceDisplayLabel(source) {
  const labels = {
    server_push: "servidor",
    bridge: "bridge",
    sync: "sync",
    inbox: "bandeja",
    upload: "carga",
    download: "descarga"
  };
  return labels[source] || source;
}
function formatSpeed(current, previous, nowMs) {
  void nowMs;
  if (!current || !previous || typeof current !== "object" || typeof previous !== "object") {
    return NEUTRAL_SPEED;
  }
  const currentBytes = finiteNumberOrNull(current.bytes);
  const previousBytes = finiteNumberOrNull(previous.bytes);
  if (currentBytes === null || previousBytes === null) return NEUTRAL_SPEED;
  const currentUpdatedMs = sampleUpdatedMs(current);
  const previousUpdatedMs = sampleUpdatedMs(previous);
  if (currentUpdatedMs === null || previousUpdatedMs === null) return NEUTRAL_SPEED;
  const dtMs = currentUpdatedMs - previousUpdatedMs;
  const deltaBytes = currentBytes - previousBytes;
  if (!Number.isFinite(dtMs) || !Number.isFinite(deltaBytes)) return NEUTRAL_SPEED;
  if (dtMs <= 0 || deltaBytes < 0) return NEUTRAL_SPEED;
  if (samplePhase(current) !== samplePhase(previous)) return NEUTRAL_SPEED;
  if (sampleStarted(current) !== sampleStarted(previous)) return NEUTRAL_SPEED;
  const rateBytesPerSecond = deltaBytes / (dtMs / 1e3);
  if (!Number.isFinite(rateBytesPerSecond) || rateBytesPerSecond < 0) return NEUTRAL_SPEED;
  return formatSpeedBytes(rateBytesPerSecond) + "/s";
}
var speedSamples = /* @__PURE__ */ new Map();
function sampleTransferSpeed(rpId, currentStatus) {
  const key = String(rpId);
  const current = speedSampleFromStatus(currentStatus);
  if (!current) {
    speedSamples.delete(key);
    return NEUTRAL_SPEED;
  }
  const previous = speedSamples.get(key) || null;
  if (previous && current.updatedMs === previous.updatedMs && current.bytes === previous.bytes && current.phase === previous.phase && current.started === previous.started) {
    return previous.speed || NEUTRAL_SPEED;
  }
  const resetConditions = Boolean(previous && (current.updatedMs - previous.updatedMs < 0 || current.bytes - previous.bytes < 0 || current.phase !== previous.phase || current.started !== previous.started));
  if (resetConditions) speedSamples.delete(key);
  const speed = formatSpeed(current, previous, void 0);
  speedSamples.set(key, { ...current, speed });
  return speed;
}
function speedSampleFromStatus(status) {
  if (!status || typeof status !== "object") return null;
  const bytes = finiteNumberOrNull(status.bytes);
  const updatedMs = sampleUpdatedMs(status);
  if (bytes === null || updatedMs === null) return null;
  return {
    bytes,
    updatedMs,
    phase: samplePhase(status),
    started: sampleStarted(status),
    speed: NEUTRAL_SPEED
  };
}
function finiteNumberOrNull(value) {
  if (value == null || value === "") return null;
  const n = Number(value);
  return Number.isFinite(n) ? n : null;
}
function sampleUpdatedMs(sample) {
  if (!sample || typeof sample !== "object") return null;
  const explicit = sample.updatedMs ?? sample.updated_ms ?? sample.updatedAtMs ?? sample.updated_at_ms;
  if (explicit != null && explicit !== "") {
    const explicitNumber = Number(explicit);
    if (Number.isFinite(explicitNumber)) return explicitNumber;
  }
  const raw = sample.updatedMs ?? sample.updated ?? sample.updated_at ?? sample.updatedAt;
  if (raw == null || raw === "") return null;
  if (typeof raw === "number") return Number.isFinite(raw) ? raw : null;
  const text = String(raw).trim();
  if (!text) return null;
  if (/^[+-]?(?:\d+|\d*\.\d+)$/.test(text)) {
    const numeric = Number(text);
    return Number.isFinite(numeric) ? numeric : null;
  }
  const parsed = Date.parse(text);
  return Number.isFinite(parsed) ? parsed : null;
}
function samplePhase(sample) {
  return sample && sample.phase != null ? String(sample.phase) : "";
}
function sampleStarted(sample) {
  if (!sample || typeof sample !== "object") return "";
  const raw = sample.started ?? sample.started_at ?? sample.startedAt ?? sample.startedMs ?? "";
  if (raw == null || raw === "") return "";
  return String(raw);
}
function formatSpeedBytes(bytesPerSecond) {
  if (bytesPerSecond === 0) return "0 B";
  const k = 1024;
  const sizes = ["B", "KB", "MB", "GB", "TB"];
  let i = Math.floor(Math.log(bytesPerSecond) / Math.log(k));
  if (!Number.isFinite(i)) i = 0;
  i = Math.max(0, Math.min(i, sizes.length - 1));
  const scaled = bytesPerSecond / Math.pow(k, i);
  const value = parseFloat(scaled.toFixed(2));
  if (value === 0 && scaled > 0) return "< 1 B";
  return value + " " + sizes[i];
}
function _resetTransferPanelForTests() {
  dismissed.clear();
  speedSamples.clear();
}

// web/static/features/sync/transfer-panel-actions.js
function setTransferProjectsCache(projects) {
  transferProjectsCache = Array.isArray(projects) ? projects : [];
}
async function queryTransferStatus(kind, id) {
  try {
    const resp = await apiRaw(`/api/remote-projects/${kind}/status?id=${encodeURIComponent(id)}`);
    if (!resp.ok) return { ok: false, active: false, status: {} };
    const st = await resp.json();
    return { ok: true, active: st && st.active === true, status: st || {} };
  } catch (_) {
    return { ok: false, active: false, status: {} };
  }
}
function resetTransferAttempt(id) {
  const key = String(id);
  transferActionResults[key] = null;
  transferActivityCache[key] = [];
  transferActivityLoaded.delete(key);
}
function hasCachedTransferConclusion(list) {
  const entries = Array.isArray(list) ? list.filter(Boolean) : [];
  return entries.some((entry) => {
    const type = transferActivityType(entry);
    return /^sync_(push|pull)_(failed|received|success|completed)$/.test(type);
  });
}
var transferStore = {
  state: {},
  // { [rpId]: status payload from /api/remote-projects/push/status }
  subscribers: [],
  timer: null,
  skipTicks: 0,
  // error backoff: ticks to skip before retrying
  errorStreak: 0,
  reseedCounter: 0,
  // 24.15-01 (D-24.15-01): ticks since boot seed
  reseedInFlight: false,
  // guards overlapping async reseeds (500 ms timer does not await)
  reseedEnabled: false,
  // set by the boot seed; keeps the single timer alive
  reseedEveryTicks: 20,
  // reseed cadence: every 20 ticks = 10 s
  completionCallbacks: {},
  // { [id]: [fn,...] } run once when a transfer goes inactive
  subscribe(fn) {
    if (typeof fn === "function" && !this.subscribers.includes(fn)) this.subscribers.push(fn);
  },
  // Register a one-shot callback fired when `id` reports `active:false`.
  // No second timer; piggybacks on the single shared poll.
  onCompleteOnce(id, fn) {
    if (typeof fn !== "function") return;
    const key = String(id);
    if (!this.completionCallbacks[key]) this.completionCallbacks[key] = [];
    this.completionCallbacks[key].push(fn);
  },
  flushCompletion(id) {
    const key = String(id);
    const callbacks = this.completionCallbacks[key] || [];
    delete this.completionCallbacks[key];
    for (const fn of callbacks) {
      try {
        Promise.resolve(fn()).catch(() => {
        });
      } catch (_) {
      }
    }
  },
  // Canonical store key: legacy String(rpId) by default; when the backend
  // emits detailed source/direction/session_id, key by those so one row per
  // transfer coexists with the legacy rpId row.
  transferStoreKey(id, source, direction, sessionID) {
    const rpKey = String(id);
    if (!source && !direction && !sessionID) return rpKey;
    return `${rpKey}|${source || ""}|${direction || ""}|${sessionID || ""}`;
  },
  startPolling(id, phase, source, direction, sessionID) {
    const key = this.transferStoreKey(id, source, direction, sessionID);
    const prev = this.state[key] || {};
    const startingNewAttempt = !this.state[key] || prev.active === false;
    if (startingNewAttempt) resetTransferAttempt(key);
    if (startingNewAttempt && (phase === "push" || phase === "pull")) {
      try {
        if (typeof dismissed !== "undefined" && dismissed) {
          dismissed.delete(String(id));
          dismissed.delete(key);
        }
      } catch (_) {
      }
      try {
        if (typeof transferCleared !== "undefined" && transferCleared && transferCleared.has(String(id))) {
          transferCleared.delete(String(id));
          transferCleared.delete(key);
          if (typeof persistTransferCleared === "function") persistTransferCleared();
        }
      } catch (_) {
      }
    }
    if (startingNewAttempt) {
      const entry = {
        ...prev,
        active: true,
        idle: false,
        phase: phase || (prev.phase === "push" || prev.phase === "pull" ? prev.phase : null),
        initial: true,
        sawActive: false,
        startedAt: Date.now(),
        rpId: id
      };
      if (source) entry.source = source;
      if (phase === "push" || phase === "pull") {
        entry.direction = direction || phase;
        entry.bytes = 0;
        entry.total = 0;
        delete entry.resolvedStatus;
      } else if (!direction && (prev.phase === "push" || prev.phase === "pull")) {
        entry.direction = prev.phase;
      } else if (direction) {
        entry.direction = direction;
      }
      if (sessionID) entry.session_id = sessionID;
      this.state[key] = entry;
    } else if (phase && prev.phase !== phase) {
      const switched = { ...prev, phase, direction: direction || phase, bytes: 0, total: 0 };
      delete switched.resolvedStatus;
      this.state[key] = switched;
    }
    this.ensureTimer();
  },
  // 24.15-01 (D-24.15-01): the store's single 500 ms timer, extracted so
  // the boot seed can arm it even with zero projects. Still the only
  // setInterval inside this block (gate test pins it).
  ensureTimer() {
    if (!this.timer) this.timer = setInterval(() => this.tick(), 500);
  },
  stopPolling(id) {
    delete this.completionCallbacks[String(id)];
    this.maybeStop();
  },
  // 24.5-GAP: "eliminar descargas completadas" removes the row AND its
  // in-memory status so no later poll can resurrect it. No file is touched
  // and no endpoint is called; this is UI/state hygiene only (INV-18).
  clear(id) {
    const key = String(id);
    delete this.state[id];
    delete this.completionCallbacks[key];
    if (typeof resetTransferAttempt === "function") resetTransferAttempt(key);
    if (typeof transferActionResults === "object" && transferActionResults) delete transferActionResults[key];
    if (typeof transferActivityCache === "object" && transferActivityCache) delete transferActivityCache[key];
    if (typeof transferActivityLoaded === "object" && transferActivityLoaded) transferActivityLoaded.delete(key);
    this.maybeStop();
  },
  hasPollingWork() {
    return Object.entries(this.state).some(([key, st]) => st && st.active !== false && /^\d+$/.test(key) && !st.manual);
  },
  maybeStop() {
    if (this.timer && !this.reseedEnabled && !this.hasPollingWork()) {
      clearInterval(this.timer);
      this.timer = null;
      this.skipTicks = 0;
      this.errorStreak = 0;
    }
  },
  publish() {
    this.subscribers.forEach((fn) => fn(this.state));
  },
  async tick() {
    if (this.skipTicks > 0) {
      this.skipTicks--;
      return;
    }
    this.reseedCounter++;
    if (this.reseedEnabled && !this.reseedInFlight && this.reseedCounter % this.reseedEveryTicks === 0) {
      this.reseedInFlight = true;
      try {
        await reseedTransferIdsFromRemoteProjects();
      } finally {
        this.reseedInFlight = false;
      }
    }
    const ids = Object.keys(this.state).filter((id) => this.state[id] && this.state[id].active !== false && /^\d+$/.test(id) && !this.state[id].manual);
    if (ids.length === 0) {
      this.maybeStop();
      return;
    }
    let hadError = false;
    for (const id of ids) {
      const key = String(id);
      const prev = this.state[id] || {};
      const [push, pull] = await Promise.all([
        queryTransferStatus("push", id),
        queryTransferStatus("pull", id)
      ]);
      if (!push.ok || !pull.ok) {
        hadError = true;
        continue;
      }
      this.errorStreak = 0;
      const liveReports = [];
      if (push.active) liveReports.push({ endpoint: "push", status: push.status });
      if (pull.active) liveReports.push({ endpoint: "pull", status: pull.status });
      const hasLiveReport = liveReports.length > 0;
      var activeStatus = hasLiveReport ? liveReports[0].status : null;
      if (hasLiveReport) {
        transferActionResults[key] = null;
        const liveCompoundKeys = /* @__PURE__ */ new Set();
        let anchorWritten = false;
        for (const report of liveReports) {
          const liveStatus = report.status || {};
          const liveDirection = liveStatus.direction || (liveStatus.phase === "push" || liveStatus.phase === "upload" ? "push" : liveStatus.phase === "pull" || liveStatus.phase === "download" ? "pull" : null);
          const livePhase = liveStatus.phase === "push" || liveStatus.phase === "pull" ? liveStatus.phase : liveDirection === "push" || liveDirection === "upload" ? "push" : liveDirection === "pull" || liveDirection === "download" ? "pull" : report.endpoint;
          const directionForKey = liveDirection || report.endpoint;
          const compoundKey = this.transferStoreKey(
            id,
            liveStatus.source || "",
            directionForKey,
            liveStatus.session_id || ""
          );
          liveCompoundKeys.add(compoundKey);
          this.state[compoundKey] = {
            ...this.state[compoundKey] || {},
            ...liveStatus,
            direction: directionForKey,
            phase: livePhase,
            active: true,
            sawActive: true,
            initial: false,
            rpId: id
          };
          if (!anchorWritten) {
            this.state[id] = {
              ...liveStatus,
              direction: directionForKey,
              phase: livePhase,
              active: true,
              sawActive: true,
              initial: false,
              anchor: true
            };
            anchorWritten = true;
          }
        }
        for (const siblingKey of Object.keys(this.state)) {
          if (!siblingKey.startsWith(key + "|") || liveCompoundKeys.has(siblingKey)) continue;
          const stale = { ...this.state[siblingKey], active: false, idle: true };
          delete stale.resolvedStatus;
          this.state[siblingKey] = stale;
        }
        if (transferActivityLoaded.has(key) && hasCachedTransferConclusion(transferActivityCache[key] || [])) {
          await ensureTransferActivity(id, true);
        }
        continue;
      }
      this.state[id] = { ...prev, active: false };
      const activityForId = Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [];
      const actionResult = transferActionResults[key] || null;
      const viewWithoutResolvedStatus = (view) => {
        const stripped = { ...view || {} };
        delete stripped.resolvedStatus;
        return stripped;
      };
      let resolved;
      try {
        resolved = resolveRowStatus(viewWithoutResolvedStatus(this.state[id]), activityForId, actionResult);
      } catch (_) {
        resolved = { status: "fallido", cause: transferFailureCause(this.state[id], actionResult) };
      }
      if (resolved.status === "fallido" || resolved.status === "reintentando" || Boolean(transferActionResults[key])) {
        await ensureTransferActivity(id, transferActivityLoaded.has(key));
      }
      try {
        resolved = resolveRowStatus(
          viewWithoutResolvedStatus(this.state[id]),
          Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [],
          actionResult
        );
      } catch (_) {
        resolved = { status: "fallido", cause: transferFailureCause(this.state[id], actionResult) };
      }
      const currentPhase = this.state[id] && this.state[id].phase;
      if (!prev.sawActive && !activeStatus && currentPhase !== "push" && currentPhase !== "pull") {
        const inferredPhase = inferTransferPhaseFromActivity(transferActivityCache[key] || []);
        if (inferredPhase) this.state[id] = { ...this.state[id], phase: inferredPhase };
      }
      let relevantActivity = (transferActivityCache[key] || []).filter((entry) => {
        if (!entry) return false;
        const type = transferActivityType(entry);
        return TRANSFER_ACTIVITY_ACTIONS.has(type) && !type.endsWith("_started");
      });
      const hadRealTransfer = prev.phase === "push" || prev.phase === "pull" || Boolean(transferActionResults[key]);
      const neverSawActive = !prev.sawActive;
      const withinStartGrace = neverSawActive && Date.now() - (prev.startedAt || 0) < 6e4;
      if (hadRealTransfer && withinStartGrace && !actionResult && relevantActivity.length === 0) {
        await ensureTransferActivity(id, transferActivityLoaded.has(key));
        relevantActivity = (transferActivityCache[key] || []).filter((entry) => {
          if (!entry) return false;
          const type = transferActivityType(entry);
          return TRANSFER_ACTIVITY_ACTIONS.has(type) && !type.endsWith("_started");
        });
        if (relevantActivity.length === 0) {
          this.state[id] = { ...prev, active: true, initial: true, idle: false };
          continue;
        }
        const refreshedForId = Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [];
        try {
          resolved = resolveRowStatus(viewWithoutResolvedStatus(this.state[id]), refreshedForId, actionResult);
        } catch (_) {
          resolved = { status: "fallido", cause: "No se pudo completar la transferencia." };
        }
      }
      const realFailure = Boolean(actionResult && actionResult.error) || (transferActivityCache[key] || []).some((entry) => isCurrentAttemptFailure(entry, prev.startedAt));
      const resolvedStatus = resolved.status === "fallido" && !realFailure ? "neutral" : resolved.status;
      const sawActive = Boolean(prev.sawActive);
      const cleanTerminal = resolvedStatus === "completado" || resolvedStatus === "fallido" && realFailure;
      const shouldRetire = cleanTerminal;
      const noRealAttempt = !sawActive && !actionResult && relevantActivity.length === 0;
      this.state[id] = { ...this.state[id], resolvedStatus };
      if (shouldRetire || noRealAttempt) {
        this.state[id] = { ...this.state[id], idle: true, resolvedStatus };
      }
      for (const siblingKey of Object.keys(this.state)) {
        if (!siblingKey.startsWith(key + "|")) continue;
        this.state[siblingKey] = {
          ...this.state[siblingKey],
          active: false,
          idle: this.state[id].idle === true ? true : this.state[siblingKey].idle === true,
          resolvedStatus
        };
      }
      this.flushCompletion(id);
    }
    if (hadError) {
      this.errorStreak = Math.min(this.errorStreak + 1, 5);
      this.skipTicks = this.errorStreak;
    }
    this.maybeStop();
    this.publish();
  }
};
var activeToastTransferId = null;
var transferAborts = /* @__PURE__ */ new Map();
function renderTransferToastState(state) {
  const toast = document.getElementById("transfer-toast");
  if (!toast || activeToastTransferId === null) return;
  const st = state[activeToastTransferId];
  if (!st) {
    toast.classList.add("hidden");
    return;
  }
  toast.classList.remove("hidden");
  if (st.initial) {
    setTransferBar(0, st.phase);
    return;
  }
  const pct = st.total > 0 ? Math.min(100, Math.round(st.bytes * 100 / st.total)) : null;
  const via = st.transport === "p2p" ? " (P2P)" : "";
  document.getElementById("transfer-toast-text").textContent = `${st.phase === "push" ? "Enviando" : "Recibiendo"}${via}\u2026 ` + (pct !== null ? `${pct}% \xB7 ` : "") + formatBytes(st.bytes) + (st.total > 0 ? ` / ${formatBytes(st.total)}` : "");
  setTransferBar(pct === null ? -1 : pct, st.phase);
}
function showTransferToast(id, phase) {
  const key = String(id);
  const toast = document.getElementById("transfer-toast");
  setTransferBar(0, phase);
  activeToastTransferId = id;
  if (toast) toast.classList.remove("hidden");
  resetTransferAttempt(key);
  transferStore.startPolling(id, phase);
  renderTransferPanelState(transferStore.state);
}
function hideTransferToast(id, transferResult = null, phase = null) {
  if (activeToastTransferId === id || activeToastTransferId === String(id)) activeToastTransferId = null;
  const toast = document.getElementById("transfer-toast");
  if (toast) toast.classList.add("hidden");
  if (transferResult !== null) {
    return settleTransfer(id, phase, transferResult);
  }
  renderTransferPanelState(transferStore.state);
  return Promise.resolve();
}
function cancelTransfer(key) {
  const k = String(key);
  const st = transferStore.state[k];
  if (!st) {
    showToast("No se encontr\xF3 la transferencia", "error");
    return;
  }
  const ctl = transferAborts.get(k);
  if (ctl && !ctl.signal.aborted) {
    ctl.abort();
    transferAborts.delete(k);
    showToast("Transferencia interrumpida", "info");
    renderTransferPanelState(transferStore.state);
    return;
  }
  if (st.parked) {
    const parkingId = /^\d+$/.test(k) ? Number(k) : st.rpId != null ? Number(st.rpId) : null;
    if (Number.isFinite(parkingId) && parkingId > 0) {
      cancelParkingEntry2(parkingId, st.source || "");
      renderTransferPanelState(transferStore.state);
      return;
    }
  }
  showToast("No se pudo interrumpir la transferencia; el servidor sigue ejecut\xE1ndola.", "warning");
}
function setTransferBar(pct, phase) {
  const fill = document.getElementById("transfer-bar-fill");
  if (!fill) return;
  if (pct < 0 || pct === void 0) {
    fill.style.width = "30%";
    fill.classList.add("indeterminate");
  } else {
    fill.classList.remove("indeterminate");
    fill.style.width = pct + "%";
  }
}
var transferProjectsCache = [];
var transferActivityCache = {};
var transferActionResults = {};
var transferActivityLoaded = /* @__PURE__ */ new Set();
var transferAnnouncedStatuses = /* @__PURE__ */ new Map();
function panelStatusLabel(status) {
  return STATUS_LABELS[status] || STATUS_LABELS.neutral;
}
function panelDirectionLabel(direction) {
  if (direction === "subiendo") return "Subida";
  if (direction === "bajando") return "Bajada";
  return "Progreso";
}
function panelDirectionText(direction) {
  if (direction === "subiendo") return "\u2191 subiendo";
  if (direction === "bajando") return "\u2193 bajando";
  return "sin direcci\xF3n";
}
function formatTransferBytes(value) {
  const n = Number(value);
  return formatBytes(Number.isFinite(n) && n > 0 ? n : 0);
}
function pickRelevantTransfer(rows) {
  const priority = { fallido: 4, reintentando: 3, subiendo: 2, bajando: 2, completado: 1, neutral: 0 };
  let best = null;
  for (const row of rows) {
    if (!best || (priority[row.status] || 0) > (priority[best.status] || 0)) best = row;
  }
  return best;
}
function makePanelSpan(className, text) {
  const span = document.createElement("span");
  span.className = className;
  span.textContent = text == null ? "" : String(text);
  return span;
}
function renderTransferPanelRow(row) {
  const li = document.createElement("li");
  li.className = "transfer-panel-row";
  li.setAttribute("data-rp-id", String(row.rpId));
  li.setAttribute("data-row-key", String(row.id !== void 0 && row.id !== null ? row.id : row.rpId));
  const head = document.createElement("div");
  head.className = "transfer-panel-row-head";
  head.appendChild(makePanelSpan("transfer-panel-name", ""));
  head.appendChild(makePanelSpan("transfer-panel-direction", ""));
  head.appendChild(makePanelSpan("transfer-panel-row-status", ""));
  li.appendChild(head);
  const progress = document.createElement("progress");
  progress.className = "transfer-panel-progress";
  progress.max = 100;
  progress.setAttribute("max", "100");
  progress.setAttribute("aria-label", "");
  li.appendChild(progress);
  const meta = document.createElement("div");
  meta.className = "transfer-panel-meta";
  const bytesTotal = document.createElement("div");
  bytesTotal.className = "transfer-panel-bytes";
  meta.appendChild(bytesTotal);
  const pctLine = document.createElement("div");
  pctLine.className = "transfer-panel-pct";
  meta.appendChild(pctLine);
  const speed = document.createElement("div");
  speed.className = "transfer-panel-speed";
  meta.appendChild(speed);
  li.appendChild(meta);
  updateTransferPanelRow(li, row);
  return li;
}
function updateTransferPanelRow(li, row) {
  const status = row.status || "neutral";
  li.className = "transfer-panel-row transfer-panel-row--" + status;
  li.setAttribute("data-rp-id", String(row.rpId));
  li.setAttribute("data-row-key", String(row.id !== void 0 && row.id !== null ? row.id : row.rpId));
  const dir = row.phase === "push" ? "push" : row.phase === "pull" ? "pull" : "";
  li.dataset.direction = dir;
  li.classList.toggle("transfer-panel-row--push", dir === "push");
  li.classList.toggle("transfer-panel-row--pull", dir === "pull");
  li.querySelector(".transfer-panel-name").textContent = row.name == null ? "" : String(row.name);
  li.querySelector(".transfer-panel-direction").textContent = panelDirectionText(row.direction);
  li.querySelector(".transfer-panel-row-status").textContent = panelStatusLabel(row.status);
  const sourceEl = li.querySelector(".transfer-panel-source");
  if (row.source) {
    if (!sourceEl) {
      const s = document.createElement("span");
      s.className = "transfer-panel-source";
      const head = li.querySelector(".transfer-panel-row-head");
      if (head) head.appendChild(s);
    }
    li.querySelector(".transfer-panel-source").textContent = sourceDisplayLabel(row.source);
  } else if (sourceEl) {
    sourceEl.remove();
  }
  if (row.session_id) {
    li.setAttribute("title", `Transferencia ${row.id} \xB7 sesi\xF3n ${row.session_id}`);
    li.setAttribute("aria-label", `${row.name} \xB7 ${panelDirectionText(row.direction)} \xB7 ${panelStatusLabel(row.status)}`);
  }
  const progress = li.querySelector(".transfer-panel-progress");
  progress.max = 100;
  progress.setAttribute("max", "100");
  progress.setAttribute("aria-label", `${panelDirectionLabel(row.direction)} de ${row.name}`);
  const pctKnown = row.pct !== null && row.pct !== void 0;
  if (pctKnown) {
    progress.value = row.pct;
    progress.setAttribute("value", String(row.pct));
  } else {
    progress.removeAttribute("value");
  }
  const totalText = row.total > 0 ? ` / ${formatTransferBytes(row.total)}` : "";
  li.querySelector(".transfer-panel-bytes").textContent = `${formatTransferBytes(row.bytes)}${totalText}`;
  li.querySelector(".transfer-panel-pct").textContent = pctKnown ? `${row.pct}%` : NEUTRAL_SPEED;
  li.querySelector(".transfer-panel-speed").textContent = `Velocidad: ${row.speed || NEUTRAL_SPEED}`;
  let cause = li.querySelector(".transfer-panel-cause");
  if (row.cause) {
    if (!cause) {
      cause = document.createElement("div");
      cause.className = "transfer-panel-cause";
      const actions2 = li.querySelector(".transfer-panel-row-actions");
      if (actions2) li.insertBefore(cause, actions2);
      else li.appendChild(cause);
    }
    cause.textContent = String(row.cause);
  } else if (cause) {
    cause.remove();
  }
  const idText = String(row.rpId);
  const idKey = String(row.id !== void 0 && row.id !== null ? row.id : row.rpId).replace(/[^a-zA-Z0-9_-]/g, "-");
  const retryDirectionKnown = row.phase === "push" || row.phase === "pull";
  const renderRetry = ["subiendo", "bajando", "reintentando"].includes(row.status) || row.status === "fallido" && retryDirectionKnown;
  const renderDismiss = row.status === "completado" || row.status === "fallido" && !retryDirectionKnown;
  let actions = li.querySelector(".transfer-panel-row-actions");
  if ((renderRetry || renderDismiss) && !actions) {
    actions = document.createElement("div");
    actions.className = "transfer-panel-row-actions";
    li.appendChild(actions);
  }
  let retry = actions ? actions.querySelector(".transfer-panel-retry") : null;
  if (renderRetry && !retry) {
    retry = document.createElement("button");
    retry.type = "button";
    retry.className = "transfer-panel-retry";
    retry.textContent = "Reintentar";
    actions.appendChild(retry);
  } else if (!renderRetry && retry) {
    retry.remove();
    retry = null;
  }
  let reason = actions ? actions.querySelector(".transfer-panel-retry-reason") : null;
  let retryDisabledReason = "";
  if (retry) {
    retry.type = "button";
    retry.dataset.action = "act_136";
    retry.dataset.op = "retry";
    retry.dataset.id = idText;
    retry.textContent = "Reintentar";
    retry.setAttribute("aria-label", `Reintentar transferencia de ${row.name}`);
    retryDisabledReason = retryReasonForStatus(row.status) || (!retryDirectionKnown ? "No se puede reintentar porque no se conoce la direcci\xF3n." : "");
    retry.disabled = row.status !== "fallido" || !retryDirectionKnown;
    retry.title = retryDisabledReason || "Reintentar esta transferencia";
    if (retryDisabledReason) {
      const reasonId = `transfer-retry-reason-${idKey}`;
      if (!reason) {
        reason = document.createElement("span");
        reason.className = "transfer-panel-retry-reason";
        actions.appendChild(reason);
      }
      reason.id = reasonId;
      reason.textContent = retryDisabledReason;
      retry.setAttribute("aria-describedby", reasonId);
    } else {
      retry.removeAttribute("aria-describedby");
      if (reason) {
        reason.remove();
        reason = null;
      }
    }
    let dismissForOrder = actions.querySelector(".transfer-panel-dismiss");
    if (reason && dismissForOrder) actions.insertBefore(reason, dismissForOrder);
  } else if (reason) {
    reason.remove();
  }
  let dismiss = actions ? actions.querySelector(".transfer-panel-dismiss") : null;
  if (renderDismiss && !dismiss) {
    dismiss = document.createElement("button");
    dismiss.type = "button";
    dismiss.className = "transfer-panel-dismiss";
    actions.appendChild(dismiss);
  } else if (!renderDismiss && dismiss) {
    dismiss.remove();
    dismiss = null;
  }
  if (dismiss) {
    dismiss.type = "button";
    dismiss.dataset.action = "act_136";
    dismiss.dataset.op = "dismiss";
    dismiss.dataset.id = idText;
    dismiss.textContent = "Ocultar aviso";
    dismiss.setAttribute("aria-label", `Ocultar aviso de ${row.name}`);
    dismiss.title = "Ocultar este aviso; no borra datos.";
  }
  let cancelBtn = actions ? actions.querySelector(".transfer-panel-cancel") : null;
  const byteStatuses = ["subiendo", "bajando", "reintentando", "iniciando"];
  const renderCancel = row.status !== "fallido" && row.active === true && byteStatuses.includes(row.status);
  const cancellable = renderCancel && (transferAborts.has(String(row.id)) || row.parked);
  if (renderCancel && !cancelBtn) {
    cancelBtn = document.createElement("button");
    cancelBtn.type = "button";
    cancelBtn.className = "transfer-panel-cancel";
    actions.appendChild(cancelBtn);
  } else if (!renderCancel && cancelBtn) {
    cancelBtn.remove();
    cancelBtn = null;
  }
  if (!renderCancel && actions) {
    const orphanCancelReason = actions.querySelector(".transfer-panel-cancel-reason");
    if (orphanCancelReason) orphanCancelReason.remove();
  }
  if (cancelBtn) {
    cancelBtn.dataset.action = "act_136";
    cancelBtn.dataset.op = "cancel";
    cancelBtn.dataset.id = String(row.id);
    cancelBtn.textContent = "Interrumpir";
    cancelBtn.setAttribute("aria-label", `Interrumpir transferencia de ${row.name}`);
    cancelBtn.disabled = !cancellable;
    cancelBtn.title = cancellable ? "Interrumpir esta transferencia" : "No se puede interrumpir esta transferencia desde aqu\xED.";
    if (!cancellable) {
      const reasonId = `transfer-cancel-reason-${idKey}`;
      let reason2 = actions.querySelector(".transfer-panel-cancel-reason");
      if (!reason2) {
        reason2 = document.createElement("span");
        reason2.className = "transfer-panel-cancel-reason";
        actions.appendChild(reason2);
      }
      reason2.id = reasonId;
      reason2.textContent = cancelBtn.title;
      cancelBtn.setAttribute("aria-describedby", reasonId);
    } else {
      const reason2 = actions.querySelector(".transfer-panel-cancel-reason");
      if (reason2) reason2.remove();
      cancelBtn.removeAttribute("aria-describedby");
    }
  }
  let clearBtn = actions ? actions.querySelector(".transfer-panel-clear") : null;
  const renderClear = row.status === "completado";
  if (renderClear && !clearBtn) {
    clearBtn = document.createElement("button");
    clearBtn.type = "button";
    clearBtn.className = "transfer-panel-clear";
    actions.appendChild(clearBtn);
  } else if (!renderClear && clearBtn) {
    clearBtn.remove();
    clearBtn = null;
  }
  if (clearBtn) {
    clearBtn.dataset.action = "act_136";
    clearBtn.dataset.op = "clear";
    clearBtn.dataset.id = idText;
    clearBtn.textContent = "Eliminar";
    clearBtn.setAttribute("aria-label", `Eliminar transferencia completada de ${row.name}`);
    clearBtn.title = "Quitar la fila y limpiar su estado; no borra archivos.";
  }
  if (actions && actions.childNodes.length === 0) actions.remove();
}
function retryReasonForStatus(status) {
  if (status === "subiendo") return "No se puede reintentar mientras la transferencia est\xE1 subiendo.";
  if (status === "bajando") return "No se puede reintentar mientras la transferencia est\xE1 bajando.";
  if (status === "reintentando") return "La transferencia ya se est\xE1 reintentando; espera a que termine.";
  return "";
}
function announceTransferPanelChanges(rows, liveRegion) {
  if (!liveRegion) return;
  const seen2 = /* @__PURE__ */ new Set();
  for (const row of rows) {
    const key = String(row.rpId);
    seen2.add(key);
    const prev = transferAnnouncedStatuses.get(key);
    if (prev !== row.status) {
      transferAnnouncedStatuses.set(key, row.status);
      if (row.status === "completado" || row.status === "fallido") {
        liveRegion.textContent = `${row.name}: ${panelStatusLabel(row.status)}`;
      }
    }
  }
  for (const key of [...transferAnnouncedStatuses.keys()]) {
    if (!seen2.has(key)) transferAnnouncedStatuses.delete(key);
  }
}
var TRANSFER_ACTIVITY_ACTIONS = /* @__PURE__ */ new Set([
  "sync_push_started",
  "sync_push_failed",
  "sync_push_received",
  "sync_push_success",
  "sync_push_completed",
  "sync_pull_started",
  "sync_pull_failed",
  "sync_pull_received",
  "sync_pull_success",
  "sync_pull_completed",
  // 24.15-05 (G-24.15-3b): background-pull success row; without it the
  // per-rpId activity cache filters the evidence out before resolution.
  "sync_completed"
]);
function transferActivityType(entry) {
  const raw = entry?.action ?? entry?.type ?? "";
  return typeof raw === "string" ? raw : String(raw || "");
}
function transferEntryAt(entry) {
  const raw = entry?.created_at ?? entry?.createdAt ?? "";
  if (raw == null || raw === "") return 0;
  if (typeof raw === "number") return Number.isFinite(raw) ? raw : 0;
  if (typeof raw === "object" && typeof raw.getTime === "function") {
    const value = raw.getTime();
    return Number.isFinite(value) ? value : 0;
  }
  const at = Date.parse(String(raw));
  return Number.isFinite(at) ? at : 0;
}
function isCurrentAttemptFailure(entry, startedAt) {
  if (!entry) return false;
  const type = transferActivityType(entry);
  if (type !== "sync_push_failed" && type !== "sync_pull_failed") return false;
  const at = transferEntryAt(entry);
  if (!at) return false;
  return !startedAt || at + 1e3 >= startedAt;
}
function inferTransferPhaseFromActivity(activity) {
  const list = Array.isArray(activity) ? activity.filter(Boolean) : [];
  let bestType = "";
  let bestAt = 0;
  for (const entry of list) {
    const type = transferActivityType(entry);
    if (!/^sync_(push|pull)_/.test(type)) continue;
    const at = transferEntryAt(entry);
    if (!at) continue;
    if (at > bestAt) {
      bestAt = at;
      bestType = type;
    }
  }
  if (bestType.startsWith("sync_push_")) return "push";
  if (bestType.startsWith("sync_pull_")) return "pull";
  return null;
}
function transferProjectName(id) {
  const key = String(id);
  for (const project of transferProjectsCache) {
    if (!project) continue;
    if (project.project_id == null && String(project.id) === key) {
      return project.project_name || project.name || "";
    }
  }
  for (const project of transferProjectsCache) {
    if (!project) continue;
    if (String(project.id) === key || String(project.project_id || "") === key) {
      return project.project_name || project.name || "";
    }
  }
  return "";
}
function activityMatchesRp(entry, id, projectName) {
  const key = String(id);
  const idFields = ["rpID", "rpId", "rp_id", "remote_project_id", "project_id", "remoteProjectId"];
  for (const field of idFields) {
    if (entry?.[field] != null && String(entry[field]) === key) return true;
  }
  const names = Array.isArray(projectName) ? projectName : [projectName];
  for (const name of names) {
    if (name && entry?.path === name) return true;
    if (name && entry?.project_name === name) return true;
  }
  return false;
}
function filterTransferActivity(all, id) {
  const list = Array.isArray(all) ? all.filter(Boolean) : [];
  const relevant = list.filter((entry) => TRANSFER_ACTIVITY_ACTIONS.has(transferActivityType(entry)));
  if (relevant.length === 0) return [];
  const key = String(id);
  const names = /* @__PURE__ */ new Set();
  for (const project of transferProjectsCache || []) {
    if (!project) continue;
    if (String(project.id) === key || String(project.project_id || "") === key) {
      const n = project.project_name || project.name || "";
      if (n) names.add(n);
    }
  }
  const fallbackName = transferProjectName(id);
  if (fallbackName) names.add(fallbackName);
  return relevant.filter((entry) => activityMatchesRp(entry, id, [...names]));
}
async function ensureTransferActivity(id, force = false, render = true) {
  const key = String(id);
  if (!force && transferActivityLoaded.has(key)) return transferActivityCache[key] || [];
  transferActivityLoaded.add(key);
  let scoped = [];
  let querySucceeded = false;
  try {
    const resp = await apiRaw("/api/activity?type=sync");
    if (resp.ok) {
      const data = await resp.json().catch(() => ({}));
      const all = Array.isArray(data) ? data : Array.isArray(data?.activities) ? data.activities : [];
      scoped = filterTransferActivity(all, id);
      querySucceeded = true;
    }
  } catch (e) {
    console.error("Transfer activity error:", e);
  }
  if (querySucceeded) {
    transferActivityCache[key] = scoped;
  }
  if (render) renderTransferPanelState(transferStore.state);
  return Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [];
}
async function settleTransfer(id, phase, transferResult) {
  const key = String(id);
  const prev = transferStore.state[id] || {};
  const effectivePhase = phase || prev.phase || transferResult?.phase || null;
  transferStore.state[id] = { ...prev, active: false, phase: effectivePhase };
  transferActionResults[key] = transferResult ? { ...transferResult, created_at: transferResult.created_at || (/* @__PURE__ */ new Date()).toISOString() } : null;
  try {
    await ensureTransferActivity(id, true, false);
  } catch (_) {
  }
  const activity = Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [];
  const realFailure = Boolean(transferActionResults[key] && transferActionResults[key].error) || activity.some((entry) => isCurrentAttemptFailure(entry, prev.startedAt));
  transferStore.flushCompletion(key);
  if (!realFailure) {
    transferStore.state[id] = { ...transferStore.state[id], idle: true, resolvedStatus: "completado" };
  }
  for (const siblingKey of Object.keys(transferStore.state)) {
    if (!siblingKey.startsWith(key + "|")) continue;
    const sibling = transferStore.state[siblingKey];
    if (!realFailure) {
      transferStore.state[siblingKey] = { ...sibling, active: false, idle: true, resolvedStatus: "completado" };
    } else {
      transferStore.state[siblingKey] = { ...sibling, active: false, resolvedStatus: "fallido" };
    }
  }
  renderTransferPanelState(transferStore.state);
  transferStore.maybeStop();
}
async function seedTransferPollingFromRemoteProjects() {
  try {
    transferStore.reseedEnabled = true;
    transferStore.ensureTimer();
    const resp = await apiRaw("/api/remote-projects");
    if (!resp.ok) return;
    const remoteProjects = await resp.json();
    const projects = Array.isArray(remoteProjects) ? remoteProjects : [];
    let localProjects = [];
    try {
      const localResp = await apiRaw("/api/projects");
      if (localResp.ok) {
        const localData = await localResp.json();
        localProjects = Array.isArray(localData) ? localData : [];
      }
    } catch (_) {
      localProjects = [];
    }
    const mergedProjects = [];
    const mergedKeys = /* @__PURE__ */ new Set();
    for (const project of [...localProjects, ...projects]) {
      if (!project) continue;
      const dedupRaw = project.id ?? project.project_id;
      if (dedupRaw == null || dedupRaw === "") continue;
      const dedupKey = (project.project_id == null ? "local:" : "remote:") + String(dedupRaw);
      if (mergedKeys.has(dedupKey)) continue;
      mergedKeys.add(dedupKey);
      mergedProjects.push(project);
    }
    transferProjectsCache = mergedProjects;
    const knownIds = /* @__PURE__ */ new Set();
    for (const project of mergedProjects) {
      if (!project) continue;
      const rawId = project.id ?? project.project_id;
      if (rawId == null || rawId === "") continue;
      const id = Number(rawId);
      if (!Number.isInteger(id)) continue;
      knownIds.add(String(id));
      transferStore.startPolling(id, null);
    }
    for (const key of Object.keys(transferStore.state)) {
      const st = transferStore.state[key];
      if (!st || st.active === true || st.manual) continue;
      if (knownIds.has(String(key).split("|")[0])) continue;
      transferStore.clear(key);
    }
    renderTransferPanelState(transferStore.state);
  } catch (e) {
    console.error("Remote projects error:", e);
  }
}
async function reseedTransferIdsFromRemoteProjects() {
  try {
    const resp = await apiRaw("/api/remote-projects");
    if (!resp.ok) return;
    const remoteProjects = await resp.json();
    const projects = Array.isArray(remoteProjects) ? remoteProjects : [];
    let localProjects = [];
    try {
      const localResp = await apiRaw("/api/projects");
      if (localResp.ok) {
        const localData = await localResp.json();
        localProjects = Array.isArray(localData) ? localData : [];
      }
    } catch (_) {
      localProjects = [];
    }
    const mergedProjects = [];
    const mergedKeys = /* @__PURE__ */ new Set();
    for (const project of [...localProjects, ...projects]) {
      if (!project) continue;
      const dedupRaw = project.id ?? project.project_id;
      if (dedupRaw == null || dedupRaw === "") continue;
      const dedupKey = (project.project_id == null ? "local:" : "remote:") + String(dedupRaw);
      if (mergedKeys.has(dedupKey)) continue;
      mergedKeys.add(dedupKey);
      mergedProjects.push(project);
    }
    transferProjectsCache = mergedProjects;
    const knownIds = /* @__PURE__ */ new Set();
    for (const project of mergedProjects) {
      if (!project) continue;
      const rawId = project.id ?? project.project_id;
      if (rawId == null || rawId === "") continue;
      const id = Number(rawId);
      if (!Number.isInteger(id)) continue;
      const key = String(id);
      knownIds.add(key);
      if (transferCleared.has(key) || dismissed.has(key)) continue;
      const existing = transferStore.state[key];
      if (!existing) {
        transferStore.startPolling(id, null);
        continue;
      }
      if (existing.active !== false) continue;
      const [push, pull] = await Promise.all([
        queryTransferStatus("push", id),
        queryTransferStatus("pull", id)
      ]);
      const current = transferStore.state[key];
      if (!current || current !== existing || current.active !== false) continue;
      let activePhase = null;
      if (push.active) activePhase = "push";
      else if (pull.active) activePhase = "pull";
      if (activePhase) transferStore.startPolling(id, activePhase);
    }
    for (const key of Object.keys(transferStore.state)) {
      const st = transferStore.state[key];
      if (!st || st.active === true || st.manual) continue;
      if (knownIds.has(String(key).split("|")[0])) continue;
      transferStore.clear(key);
    }
    renderTransferPanelState(transferStore.state);
  } catch (e) {
    console.error("Remote projects error:", e);
  }
}
function captureTransferPanelFocus(list, panel) {
  const active = document.activeElement || null;
  if (!active) return null;
  const dataset = active.dataset || {};
  const getAttr = typeof active.getAttribute === "function" ? active.getAttribute.bind(active) : () => null;
  const containingRow = typeof active.closest === "function" ? active.closest(".transfer-panel-row") : null;
  const rowId = containingRow && typeof containingRow.getAttribute === "function" ? containingRow.getAttribute("data-rp-id") || "" : "";
  const rowKey = containingRow && typeof containingRow.getAttribute === "function" ? containingRow.getAttribute("data-row-key") || "" : "";
  const rowElements = list && typeof list.querySelectorAll === "function" ? Array.from(list.querySelectorAll(".transfer-panel-row")) : [];
  return {
    element: active,
    idValue: active.id || "",
    action: getAttr("data-action") || dataset.action || "",
    op: getAttr("data-op") || dataset.op || "",
    id: getAttr("data-id") || dataset.id || "",
    rowId,
    rowKey,
    rowIndex: rowKey ? rowElements.findIndex((row) => row.getAttribute("data-row-key") === rowKey) : rowId ? rowElements.findIndex((row) => row.getAttribute("data-rp-id") === rowId) : -1,
    wasInsideList: Boolean(list && typeof list.contains === "function" && list.contains(active)),
    wasInsidePanel: Boolean(panel && typeof panel.contains === "function" && panel.contains(active))
  };
}
function findTransferButton(root, predicate) {
  if (!root || typeof root.querySelectorAll !== "function") return null;
  const buttons = Array.from(root.querySelectorAll("button"));
  return buttons.find((button) => !button.disabled && predicate(button)) || buttons.find(predicate) || null;
}
function matchingTransferButton(list, snapshot) {
  if (!snapshot || !snapshot.action || !snapshot.op || !snapshot.id) return null;
  const matches = (button) => {
    const data = button.dataset || {};
    const getAttr = typeof button.getAttribute === "function" ? button.getAttribute.bind(button) : () => null;
    return (getAttr("data-action") || data.action) === snapshot.action && (getAttr("data-op") || data.op) === snapshot.op && (getAttr("data-id") || data.id) === snapshot.id;
  };
  if (snapshot.rowKey) {
    const inOwnRow = findTransferButton(list, (button) => matches(button) && typeof button.closest === "function" && (() => {
      const r = button.closest(".transfer-panel-row");
      return r && r.getAttribute("data-row-key") === snapshot.rowKey;
    })());
    if (inOwnRow) return inOwnRow;
  }
  return findTransferButton(list, matches);
}
function sensibleTransferRowButton(row) {
  if (!row) return null;
  return findTransferButton(row, (button) => button.classList && button.classList.contains("transfer-panel-retry")) || findTransferButton(row, (button) => button.classList && button.classList.contains("transfer-panel-dismiss")) || findTransferButton(row, () => true);
}
function restoreTransferPanelFocus(list, toggleBtn, snapshot) {
  if (!snapshot || !snapshot.wasInsidePanel) return;
  if (document.activeElement === snapshot.element) return;
  let target = matchingTransferButton(list, snapshot);
  if (!target && snapshot.idValue === "transfer-panel-toggle") target = toggleBtn;
  if (!target && list && typeof list.querySelectorAll === "function") {
    const rows = Array.from(list.querySelectorAll(".transfer-panel-row"));
    const rowIndex = snapshot.rowIndex >= 0 ? snapshot.rowIndex : snapshot.rowKey ? rows.findIndex((row) => row.getAttribute("data-row-key") === snapshot.rowKey) : snapshot.rowId ? rows.findIndex((row) => row.getAttribute("data-rp-id") === snapshot.rowId) : -1;
    const preferredRow = rowIndex >= 0 ? rows[Math.min(rowIndex, rows.length - 1)] || rows[rowIndex - 1] || rows[0] : rows[0];
    target = sensibleTransferRowButton(preferredRow || rows[0]);
  }
  if (!target) target = toggleBtn;
  if (target && target.tagName !== "PROGRESS" && typeof target.focus === "function") target.focus();
}
function renderTransferPanelRows(list, rows) {
  const existing = /* @__PURE__ */ new Map();
  for (const child of Array.from(list.children)) {
    if (!child || child.nodeType !== 1 || !child.classList || !child.classList.contains("transfer-panel-row")) {
      if (child && typeof child.remove === "function") child.remove();
      continue;
    }
    const key = child.getAttribute("data-row-key") || child.getAttribute("data-rp-id") || "";
    if (key && !existing.has(key)) existing.set(key, child);
    else if (typeof child.remove === "function") child.remove();
  }
  const seen2 = /* @__PURE__ */ new Set();
  for (const row of rows) {
    const key = String(row.id !== void 0 && row.id !== null ? row.id : row.rpId);
    seen2.add(key);
    const retained = existing.get(key);
    if (retained) {
      updateTransferPanelRow(retained, row);
    } else {
      list.appendChild(renderTransferPanelRow(row));
    }
  }
  for (const [key, li] of existing) {
    if (!seen2.has(key) && li && typeof li.remove === "function") li.remove();
  }
}
var transferPanelUserHidden = true;
try {
  transferPanelUserHidden = localStorage.getItem("transferPanelUserHidden") !== "0";
} catch (_) {
}
var transferCleared = /* @__PURE__ */ new Set();
try {
  const stored = JSON.parse(localStorage.getItem("transferClearedIds") || "[]");
  if (Array.isArray(stored)) stored.forEach((id) => {
    const key = String(id);
    transferCleared.add(key);
    dismissed.add(key);
  });
} catch (_) {
}
function persistTransferCleared() {
  try {
    localStorage.setItem("transferClearedIds", JSON.stringify([...transferCleared]));
  } catch (_) {
  }
}
function transferClearCompleted(id) {
  const key = String(id);
  transferCleared.add(key);
  dismissed.add(key);
  persistTransferCleared();
  transferStore.clear(id);
  renderTransferPanelState(transferStore.state);
}
function getTransferPanelExpanded() {
  return transferPanelUserHidden !== true;
}
function setTransferPanelExpanded(next) {
  const toggle = document.getElementById("transfer-panel-toggle");
  const topbar = document.getElementById("btn-transferencias");
  if (toggle) toggle.setAttribute("aria-expanded", next ? "true" : "false");
  if (topbar) topbar.setAttribute("aria-expanded", next ? "true" : "false");
  transferPanelUserHidden = !next;
  try {
    localStorage.setItem("transferPanelUserHidden", next ? "1" : "0");
  } catch (_) {
  }
  renderTransferPanelState(transferStore.state);
}
function syncTransferTopbarButton(rows) {
  const btn = document.getElementById("btn-transferencias");
  const badge = document.getElementById("transfer-topbar-badge");
  const label = document.getElementById("transfer-topbar-label");
  const count = Array.isArray(rows) ? rows.length : 0;
  const activeCount = Array.isArray(rows) ? rows.filter((r) => r && (r.status === "subiendo" || r.status === "bajando" || r.status === "reintentando")).length : 0;
  if (badge) {
    badge.textContent = String(count);
    badge.classList.toggle("hidden", count === 0);
  }
  if (label) {
    const relevant = pickRelevantTransfer(rows || []);
    if (relevant && count === 1) {
      const pct = relevant.pct === null || relevant.pct === void 0 ? NEUTRAL_SPEED : `${relevant.pct}%`;
      const arrow = relevant.direction === "subiendo" ? "\u2191" : relevant.direction === "bajando" ? "\u2193" : "\u21C5";
      label.textContent = `${arrow} ${pct}`;
    } else if (count > 1) {
      label.textContent = `\u21C5 ${count}`;
    } else {
      label.textContent = "Transferencias";
    }
  }
  if (btn) {
    const expanded = getTransferPanelExpanded();
    btn.setAttribute("aria-pressed", expanded ? "true" : "false");
    btn.setAttribute("aria-expanded", expanded ? "true" : "false");
    btn.setAttribute("aria-controls", "transfer-panel-detail");
    btn.title = expanded ? "Ocultar detalle de transferencias" : "Mostrar detalle de transferencias";
    btn.classList.toggle("has-active-transfer", activeCount > 0);
  }
}
if (typeof document !== "undefined") {
  document.addEventListener("espejo:manual-transfer", (ev) => {
    const d = ev && ev.detail;
    if (!d || d.id === void 0 || d.id === null) return;
    const key = String(d.id);
    if (d.type === "register") {
      if (transferStore.state[key] && transferStore.state[key].active === true) return;
      transferStore.state[key] = {
        active: true,
        idle: false,
        phase: d.phase || null,
        initial: true,
        sawActive: false,
        startedAt: Date.now(),
        bytes: 0,
        total: 0,
        manual: true,
        sourceName: d.name
      };
      if (!transferStore.timer) transferStore.timer = setInterval(() => transferStore.tick(), 500);
    } else if (d.type === "progress") {
      const st = transferStore.state[key];
      if (!st || !st.manual) return;
      st.bytes = d.bytes;
      st.total = d.total;
    } else if (d.type === "finish") {
      const st = transferStore.state[key];
      if (st && st.manual) {
        st.active = false;
        st.idle = true;
        st.resolvedStatus = d.status;
      }
    } else {
      return;
    }
    renderTransferPanelState(transferStore.state);
  });
}
function renderTransferPanelState(state) {
  if (typeof document === "undefined") return;
  const panel = document.getElementById("transfer-panel");
  if (!panel) return;
  const sourceState = state && typeof state === "object" ? state : {};
  const renderState = {};
  for (const [key, st] of Object.entries(sourceState)) {
    if (st && st.active === false && st.resolvedStatus === "completado") continue;
    if (st && st.idle === true) {
      const hasProgress = (Number(st.bytes) || 0) > 0 || (Number(st.total) || 0) > 0;
      const hasPhase = st.phase === "push" || st.phase === "pull";
      const isActive = st.active === true;
      const hasAnyPhase = st.phase != null && st.phase !== "";
      if (!hasProgress && !hasPhase && !isActive && !hasAnyPhase) continue;
    }
    renderState[key] = {
      ...st || {},
      actionResult: transferActionResults[key] || st && st.actionResult || null
    };
  }
  const rows = buildTransferRows(renderState, transferProjectsCache, transferActivityCache, dismissed);
  const toggleBtn = document.getElementById("transfer-panel-toggle");
  const detail = document.getElementById("transfer-panel-detail");
  const list = document.getElementById("transfer-panel-list");
  const summary = document.getElementById("transfer-panel-summary");
  const liveRegion = document.getElementById("transfer-panel-status");
  const expanded = toggleBtn ? toggleBtn.getAttribute("aria-expanded") === "true" : false;
  const listScrollTop = list ? list.scrollTop : 0;
  const listScrollLeft = list ? list.scrollLeft : 0;
  const panelScrollTop = panel.scrollTop;
  const panelScrollLeft = panel.scrollLeft;
  const focusSnapshot = captureTransferPanelFocus(list, panel);
  if (typeof syncTransferTopbarButton === "function") syncTransferTopbarButton(rows);
  if (rows.length === 0) {
    panel.classList.toggle("hidden", !expanded);
    panel.classList.toggle("expanded", expanded);
    if (toggleBtn) toggleBtn.setAttribute("aria-expanded", expanded ? "true" : "false");
    if (list) {
      const empty = document.createElement("li");
      empty.className = "transfer-panel-empty";
      empty.textContent = "Sin transferencias en curso ni pendientes.";
      const hint = document.createElement("small");
      hint.className = "transfer-panel-empty-hint";
      hint.textContent = "Aqu\xED aparecer\xE1n las subidas y bajadas cuando sincronices un proyecto.";
      empty.appendChild(hint);
      list.replaceChildren(empty);
    }
    if (summary) summary.textContent = "Transferencias";
    if (liveRegion) liveRegion.textContent = "";
    if (detail) detail.hidden = !expanded;
    if (list) {
      list.scrollTop = listScrollTop;
      list.scrollLeft = listScrollLeft;
    }
    panel.scrollTop = panelScrollTop;
    panel.scrollLeft = panelScrollLeft;
    restoreTransferPanelFocus(list, toggleBtn, focusSnapshot);
    announceTransferPanelChanges(rows, liveRegion);
    return;
  }
  panel.classList.toggle("hidden", !expanded);
  if (summary) {
    const relevant = pickRelevantTransfer(rows);
    const pctText = relevant.pct === null || relevant.pct === void 0 ? NEUTRAL_SPEED : `${relevant.pct}%`;
    const speedText = relevant.speed || NEUTRAL_SPEED;
    const dirLabel = relevant.direction === "subiendo" ? "\u2191 Subiendo" : relevant.direction === "bajando" ? "\u2193 Bajando" : "";
    summary.textContent = [relevant.name, dirLabel, pctText, panelStatusLabel(relevant.status), speedText].filter(Boolean).join(" \xB7 ");
  }
  if (list) renderTransferPanelRows(list, rows);
  if (detail) detail.hidden = !expanded;
  if (list) {
    list.scrollTop = listScrollTop;
    list.scrollLeft = listScrollLeft;
  }
  panel.scrollTop = panelScrollTop;
  panel.scrollLeft = panelScrollLeft;
  restoreTransferPanelFocus(list, toggleBtn, focusSnapshot);
  announceTransferPanelChanges(rows, liveRegion);
}
transferStore.subscribe(renderTransferToastState);
transferStore.subscribe((state) => renderConnectionBlocksState(state, { formatBytes }));
transferStore.subscribe(renderTransferPanelState);
function showBackupWindow(id) {
  const modal = document.getElementById("copies-panel-modal");
  if (!modal) return;
  const trigger = document.activeElement;
  const content = modal.querySelector(".modal-content");
  if (trigger && trigger.id && content) content.dataset.triggerId = trigger.id;
  modal.dataset.remoteId = String(id);
  bindDialogClose("copies-panel-modal", handleCopiesPanelClose);
  if (!modal.open) modal.showModal();
  loadBackupList(id);
}
function handleCopiesPanelClose() {
  const modal = document.getElementById("copies-panel-modal");
  if (!modal) return;
  const triggerId = modal.dataset.triggerId;
  if (triggerId) {
    const trigger = document.getElementById(triggerId);
    if (trigger) trigger.focus();
  }
}
function closeBackupWindow() {
  const modal = document.getElementById("copies-panel-modal");
  if (modal && modal.open) modal.close();
}
async function loadBackupList(id) {
  const listEl = document.getElementById("copies-list");
  const countEl = document.getElementById("copies-count");
  if (!listEl) return;
  try {
    const resp = await apiRaw(`/api/remote-projects/backups?id=${encodeURIComponent(id)}`);
    if (!resp.ok) return;
    const data = await resp.json();
    const backups = data.backups || [];
    const workspaceCopies = data.workspace_copies || [];
    const copyLabel = getWorkspaceCopyLabel({ rejected: true });
    const totalCopies = backups.length + workspaceCopies.length;
    if (countEl) countEl.textContent = totalCopies > 0 ? `(${totalCopies})` : "";
    if (!totalCopies) {
      listEl.innerHTML = renderEmptyState({ message: "Sin copias en el espacio de trabajo." });
      return;
    }
    const workspaceRows = workspaceCopies.map((c) => renderWorkspaceCopiaRow(c, escapeHtml, id)).join("");
    listEl.innerHTML = workspaceRows + backups.map((b) => {
      const restoredBadge = b.decision === "restored" ? '<span class="badge-ready">Restaurado</span>' : "";
      const keepBothBadge = b.decision === "keep_both" ? '<span class="badge-conflict">local</span>' : "";
      return `<div class="incoming-item">
                    <div class="incoming-item-info">
                        <span class="incoming-item-label">${escapeHtml(b.original_path)}${b.size ? " \xB7 " + humanSize(b.size) : ""}${restoredBadge}${keepBothBadge} \xB7 <span class="badge badge-secondary">${escapeHtml(copyLabel)}</span></span>
                        <span style="font-size:var(--fs-sm);color:var(--text-secondary);">${escapeHtml(b.category || "")}${b.created_at ? " \xB7 " + new Date(b.created_at).toLocaleString() : ""}</span>
                    </div>
                    <span class="incoming-item-actions">
                        <button class="btn btn-primary btn-sm" data-action="transfer-backup-restore" data-id="${escapeHtml(b.id)}" data-project-id="${escapeHtml(id)}">Restaurar</button>
                        <button class="btn btn-secondary btn-sm" data-action="transfer-backup-download" data-id="${escapeHtml(b.id)}">Descargar</button>
                        <button class="btn btn-danger btn-sm" data-action="transfer-backup-delete" data-id="${escapeHtml(b.id)}" data-project-id="${escapeHtml(id)}">Borrar</button>
                    </span>
                </div>`;
    }).join("");
  } catch (e) {
    console.error("Copies render error:", e);
  }
}
function humanSize(bytes) {
  if (!bytes) return "";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  let v = bytes;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return v.toFixed(v >= 10 || i === 0 ? 0 : 1) + " " + units[i];
}
function resolveTransferRowStatus(remoteProjectId, statusOverride = null) {
  const key = String(remoteProjectId);
  const st = statusOverride || transferStore.state[remoteProjectId] || transferStore.state[key] || { active: false, phase: null };
  if (st && st.idle === true) return { status: "neutral", cause: "" };
  const activity = Array.isArray(transferActivityCache[key]) ? transferActivityCache[key] : [];
  const actionResult = transferActionResults[key] || st && st.actionResult || null;
  try {
    return resolveRowStatus(st, activity, actionResult);
  } catch (_) {
    return { status: "fallido", cause: transferFailureCause(st, actionResult) };
  }
}
async function trackBackgroundSync2(remoteProjectId) {
  if (!remoteProjectId) return;
  transferStore.startPolling(remoteProjectId, "pull");
  transferStore.onCompleteOnce(remoteProjectId, () => {
    if (dismissed.has(String(remoteProjectId))) return;
    const resolved = resolveTransferRowStatus(remoteProjectId);
    if (resolved.status === "completado") {
      try {
        showSyncCompletedToast("pull", remoteProjectId);
      } catch (e) {
      }
      return;
    }
    if (resolved.status === "fallido") {
      const cause = resolved.cause || "No se pudo completar la transferencia.";
      try {
        showToast("La sincronizaci\xF3n no se pudo completar: " + cause, "error");
      } catch (e) {
      }
    }
  });
}
function onCancel() {
  const overlay = document.querySelector(".conflict-modal-overlay");
  if (overlay) {
    overlay.remove();
  }
}
var transferActionsStarted = false;
function transferActionEl(ev) {
  const t = ev && ev.target;
  return t && t.closest ? t.closest("[data-action]") : null;
}
function transferIntDataset(el, key) {
  const n = parseInt(el && el.dataset ? el.dataset[key] : "", 10);
  return Number.isInteger(n) && n > 0 ? n : void 0;
}
function initTransferActions() {
  if (transferActionsStarted) return;
  transferActionsStarted = true;
  delegateActions(/* @__PURE__ */ new Map([
    ["act_109", function invoke_closeBackupWindow_109(ev) {
      const _this = ev && ev.target;
      closeBackupWindow();
    }],
    ["act_137", function invoke_transferPanelTopbar_137() {
      setTransferPanelExpanded(!getTransferPanelExpanded());
    }],
    ["act_136", function invoke_transferPanel_136(ev) {
      const _this = ev && ev.target;
      const btn = _this && _this.closest ? _this.closest('[data-action="act_136"]') : null;
      if (!btn) return;
      const op = btn.dataset.op || "toggle";
      const rawId = btn.dataset.id;
      let id = null;
      if (rawId != null && rawId !== "" && /^\d+$/.test(String(rawId))) {
        const parsedId = Number.parseInt(String(rawId), 10);
        if (Number.isInteger(parsedId)) id = parsedId;
      }
      if (op === "cancel") {
        if (rawId == null || rawId === "") return;
        cancelTransfer(rawId);
        return;
      }
      if (op === "toggle") {
        const expanded = btn.getAttribute("aria-expanded") === "true";
        setTransferPanelExpanded(!expanded);
        return;
      }
      if (op === "retry") {
        if (id === null) return;
        const phase = transferStore.state[id] && transferStore.state[id].phase;
        if (phase === "pull") pullRemoteChanges(id);
        else if (phase === "push") pushRemoteChanges(id);
        return;
      }
      if (op === "clear") {
        if (id === null) return;
        transferClearCompleted(id);
        return;
      }
      if (op === "dismiss") {
        if (id === null) return;
        dismissed.add(String(id));
        renderTransferPanelState(transferStore.state);
        return;
      }
    }],
    ["transfer-backup-restore", (ev) => {
      const el = transferActionEl(ev);
      if (!el) return;
      const backupId = transferIntDataset(el, "id");
      const projectId = transferIntDataset(el, "projectId");
      if (backupId && projectId) restoreBackup(backupId, projectId);
    }],
    // SC3 (INV-07/08/12): resend a preserved Copia as a NEW change.
    // Sequencing lives in transfer-actions.resendCopiaAsNewChange
    // (restore ack gates the push; no own POST here — panel gate).
    ["transfer-copia-resend", async (ev) => {
      const el = transferActionEl(ev);
      if (!el) return;
      const backupId = transferIntDataset(el, "id");
      const projectId = transferIntDataset(el, "projectId");
      if (!backupId || !projectId) return;
      await resendCopiaAsNewChange(backupId, projectId, el.dataset && el.dataset.path || "");
      await loadBackupList(projectId);
    }],
    ["transfer-backup-download", (ev) => {
      const el = transferActionEl(ev);
      if (!el) return;
      const backupId = transferIntDataset(el, "id");
      if (backupId) downloadBackup(backupId);
    }],
    ["transfer-backup-delete", (ev) => {
      const el = transferActionEl(ev);
      if (!el) return;
      const backupId = transferIntDataset(el, "id");
      const projectId = transferIntDataset(el, "projectId");
      if (backupId && projectId) deleteBackup(backupId, projectId);
    }]
  ]));
}

// web/static/features/shell/backend-ready.js
async function waitForBackendReady() {
  const splash = document.getElementById("splash-screen");
  const messageEl = document.getElementById("splash-message");
  const subsystemsEl = document.getElementById("splash-subsystems");
  const delays = [1e3, 2e3, 4e3, 8e3];
  const maxDelay = 3e4;
  const deadline = Date.now() + 6e4;
  let attempt = 0;
  let subsystemsShown = false;
  while (true) {
    if (Date.now() > deadline) {
      console.error("[waitForBackendReady] Hard timeout reached after 60s \u2014 forcing splash hide");
      if (splash) splash.classList.add("hidden");
      return;
    }
    try {
      const resp = await fetch("/api/health", { credentials: "same-origin" });
      if (resp.ok) {
        updateSubsystemStatus("db", true);
        updateSubsystemStatus("storage", true);
        updateSubsystemStatus("network", true);
        updateSubsystemStatus("gate", true);
        updateSubsystemStatus("http", true);
        await new Promise((r) => setTimeout(r, 300));
        if (splash) splash.classList.add("hidden");
        return;
      }
      let data = {};
      try {
        data = await resp.json();
      } catch (parseErr) {
        console.error(`[waitForBackendReady] Attempt ${attempt + 1}: JSON parse error`, parseErr);
        data = {};
      }
      const expectedKeys = ["db_ok", "storage_ok", "network_ok", "gate_ok", "http_ok"];
      const hasExpectedKeys = expectedKeys.every((k) => k in data);
      if (!hasExpectedKeys) {
        console.warn(`[waitForBackendReady] Attempt ${attempt + 1}: health response missing expected keys`, data);
        data = {};
      }
      if (!subsystemsShown && subsystemsEl) {
        subsystemsEl.style.display = "flex";
        subsystemsShown = true;
      }
      updateSubsystemStatus("db", data.db_ok);
      updateSubsystemStatus("storage", data.storage_ok);
      updateSubsystemStatus("network", data.network_ok);
      updateSubsystemStatus("gate", data.gate_ok);
      updateSubsystemStatus("http", data.http_ok);
      const failed = [];
      if (data.db_ok === false) failed.push("base de datos");
      if (data.storage_ok === false) failed.push("almacenamiento");
      if (data.network_ok === false) failed.push("red");
      if (data.gate_ok === false) failed.push("puerta de acceso");
      if (data.http_ok === false) failed.push("servidor HTTP");
      if (messageEl) {
        const detail = failed.length ? " (" + failed.join(", ") + ")" : "";
        messageEl.textContent = "Iniciando EspejoSync..." + detail;
      }
    } catch (e) {
      console.error(`[waitForBackendReady] Attempt ${attempt + 1}: caught exception`, e);
      if (messageEl) {
        messageEl.textContent = "Iniciando EspejoSync... (conectando)";
      }
      updateSubsystemStatus("db", null);
      updateSubsystemStatus("storage", null);
      updateSubsystemStatus("network", null);
      updateSubsystemStatus("gate", null);
      updateSubsystemStatus("http", null);
    }
    const delay = attempt < delays.length ? delays[attempt] : maxDelay;
    await new Promise((r) => setTimeout(r, delay));
    attempt++;
  }
}
function updateSubsystemStatus(key, ready) {
  const el = document.getElementById("subsystem-" + key);
  const statusEl = document.getElementById("subsystem-" + key + "-status");
  const iconEl = el ? el.querySelector(".splash-subsystem-icon") : null;
  if (!el || !statusEl || !iconEl) return;
  el.classList.remove("ready", "failed", "checking");
  if (ready === true) {
    el.classList.add("ready");
    iconEl.textContent = "\u2713";
    statusEl.textContent = "Listo";
  } else if (ready === false) {
    el.classList.add("failed");
    iconEl.textContent = "\u2717";
    statusEl.textContent = "Fall\xF3";
  } else {
    el.classList.add("checking");
    iconEl.textContent = "\u23F3";
    statusEl.textContent = "Comprobando...";
  }
}

// web/static/core/dom-helpers.js
function dispatchDomEvent(ev, actions) {
  const el = ev.target && ev.target.closest ? ev.target.closest("[data-action]") : null;
  if (!el) return;
  if (ev.type === "click" && el.matches && el.matches('input[type="checkbox"], input[type="radio"]')) return;
  const fn = actions.get(el.dataset.action);
  if (typeof fn === "function") fn(ev);
}

// web/static/features/shell/changes-close.js
function closeChangesModal() {
  const modal = document.getElementById("changes-modal");
  if (!modal) return;
  closeModalFromElement(modal);
  document.dispatchEvent(new CustomEvent("espejo:destroy-changes"));
  try {
    if (typeof loadDashboard === "function") loadDashboard().catch(() => {
    });
    if (typeof loadRemoteProjects === "function") loadRemoteProjects().catch(() => {
    });
    if (typeof filesLoadDir === "function") filesLoadDir();
  } catch (e) {
    console.error("closeChangesModal refresh failed:", e);
  }
}

// web/static/features/shell/dom-actions.js
var DOM_ACTIONS = /* @__PURE__ */ new Map([
  ["act_0", function invoke_toggleMobileUserMenu_0(ev) {
    const _this = ev && ev.target;
    toggleMobileUserMenu();
  }],
  ["act_3", function invoke_closeMobileUserMenu_3(ev) {
    const _this = ev && ev.target;
    closeMobileUserMenu();
  }],
  ["act_6", function invoke_toggleDropdown_6(ev) {
    const _this = ev && ev.target;
    toggleDropdown("new-project-dropdown");
  }],
  ["act_7", function invoke_closeDropdown_7(ev) {
    const _this = ev && ev.target;
    closeDropdown("new-project-dropdown");
    showCreateProjectModal();
  }],
  ["act_12", function invoke_openPendingPanel_12(ev) {
    const _this = ev && ev.target;
    openPendingPanel();
  }],
  ["act_17", function invoke_loadPendingInboxPanel_17(ev) {
    const _this = ev && ev.target;
    loadPendingInboxPanel();
  }],
  ["act_127", function invoke_closePendingPanel_127(ev) {
    const _this = ev && ev.target;
    closePendingPanel();
  }],
  ["act_128", function invoke_loadPendingShipments_128(ev) {
    const _this = ev && ev.target;
    loadPendingShipments();
  }],
  ["act_129", function invoke_onCancel_129(ev) {
    const _this = ev && ev.target;
    onCancel();
  }],
  ["act_130", function invoke_onKeepBoth_130(ev) {
    const _this = ev && ev.target;
    document.dispatchEvent(new CustomEvent("espejo:conflict-keep-both"));
  }],
  ["act_131", function invoke_onOverwrite_131(ev) {
    const _this = ev && ev.target;
    document.dispatchEvent(new CustomEvent("espejo:conflict-overwrite"));
  }],
  ["act_132", function invoke_closeChangesModal_132(ev) {
    const _this = ev && ev.target;
    closeChangesModal();
  }],
  // D-31: one delegated eye action reveals a credential in place. The value
  // is never read or logged here — only the input's type and the button's
  // accessible name change. act_131 is owned by the conflict modal and is
  // deliberately not reused.
  ["act_133", function invoke_revealCredential_133(ev) {
    const _this = ev && ev.target;
    const btn = _this && _this.closest ? _this.closest("[data-reveal-target]") : null;
    if (!btn) return;
    const field = document.getElementById(btn.dataset.revealTarget);
    if (!field || field.type !== "password" && field.type !== "text") return;
    const wasHidden = field.type === "password";
    field.type = wasHidden ? "text" : "password";
    const label = wasHidden ? "Ocultar" : "Ver";
    btn.setAttribute("aria-label", label);
    btn.setAttribute("title", label);
    btn.setAttribute("aria-pressed", wasHidden ? "true" : "false");
  }],
  ["act_135", function invoke_this_135(ev) {
    const _this = ev && ev.target;
    _this.parentElement.remove();
  }]
]);

// web/static/features/files/files-actions.js
var extraBindersStarted = false;
function actionEl4(ev) {
  const t = ev && ev.target;
  return t && t.closest ? t.closest("[data-action]") : null;
}
function initFilesActions() {
  delegateActions(/* @__PURE__ */ new Map([
    ["act_102", () => filesBulkEditKindChanged()],
    ["act_103", () => closeModal("bulk-edit-modal")],
    ["act_104", () => {
      submitBulkEdit();
    }],
    ["files-retry", () => filesLoadDir()],
    ["files-nav", (ev) => {
      const el = actionEl4(ev);
      if (el) filesNavigateTo(el.dataset.path || "/");
    }],
    ["files-download", (ev) => {
      const el = actionEl4(ev);
      if (el) filesDownload(el.dataset.path || "", el.dataset.name || "");
    }],
    ["files-delete", (ev) => {
      const el = actionEl4(ev);
      if (el) filesDelete(el.dataset.path || "", el.dataset.name || "");
    }],
    ["files-toggle-row", (ev) => {
      const el = actionEl4(ev);
      const checkbox = ev && ev.target;
      if (!el || !checkbox) return;
      const list = checkbox.closest ? checkbox.closest('tbody[id^="pd-file-list-"]') : null;
      const tabId = list ? list.id.slice("pd-file-list-".length) : activeTabId;
      filesToggleRow(tabId, el.dataset.path || "", checkbox);
    }],
    ["files-toggle-select-all", (ev) => {
      const el = actionEl4(ev);
      if (el) filesToggleSelectAll(el.dataset.tabId || activeTabId);
    }],
    ["files-bulk-edit", (ev) => {
      const el = actionEl4(ev);
      if (el) showBulkEditModal(el.dataset.tabId || activeTabId);
    }],
    ["files-bulk-action", (ev) => {
      const el = actionEl4(ev);
      if (el) filesBulkAction(el.dataset.tabId || activeTabId, el.dataset.bulkAction || "");
    }]
  ]));
  if (extraBindersStarted) return;
  extraBindersStarted = true;
  document.addEventListener("dblclick", (ev) => {
    const t = ev && ev.target;
    const row = t && t.closest ? t.closest("tr[data-file-dir]") : null;
    if (row) filesNavigateTo(row.dataset.filePath || "/");
  });
}

// web/static/features/sync/members-trash.js
function initMembersTrash() {
  delegateActions(/* @__PURE__ */ new Map([
    ["act_138", async (ev) => {
      await resolveMembershipFromButton(ev, "include");
    }],
    ["act_139", async (ev) => {
      await resolveMembershipFromButton(ev, "exclude");
    }]
  ]));
}
async function resolveMembershipFromButton(ev, decision) {
  const _this = ev && ev.target;
  const btn = _this && _this.closest ? _this.closest('[data-action="act_138"],[data-action="act_139"]') : null;
  if (!btn) return;
  const did = btn.dataset.did || "";
  const changeId = Number.parseInt(btn.dataset.changeId || "", 10);
  const projectId = Number.parseInt(btn.dataset.projectId || "", 10);
  if (!did || !Number.isInteger(changeId) || changeId <= 0 || !Number.isInteger(projectId) || projectId <= 0) return;
  let resp;
  try {
    resp = await apiRaw("/api/projects/members", {
      method: "POST",
      body: JSON.stringify({ project_id: projectId, did, change_id: changeId, action: "resolve_membership", decision })
    });
  } catch (e) {
    showToast(e && e.message || "Error al resolver la membres\xEDa", "error");
    return;
  }
  if (!resp.ok) {
    const err = await resp.json().catch(() => ({}));
    showToast(err.error || "No se pudo resolver la membres\xEDa", "error");
    return;
  }
  showToast(decision === "include" ? "Miembro incluido; el cambio sigue pendiente" : "Miembro no incluido; cambio rechazado", "success");
  const container = btn.closest ? btn.closest('[id^="pd-members-"]') : null;
  const tabId = container && container.id ? container.id.slice("pd-members-".length) : activeTabId;
  try {
    await loadMembersSidebar2(tabId);
  } catch (e) {
  }
  try {
    dispatchOpenChanges(projectId);
  } catch (e) {
  }
}

// web/static/features/projects/projects-actions.js
var bulkSearchStarted = false;
function actionEl5(ev) {
  const t = ev && ev.target;
  return t && t.closest ? t.closest("[data-action]") : null;
}
function intDataset(el, key) {
  const n = parseInt(el && el.dataset ? el.dataset[key] : "", 10);
  return Number.isInteger(n) && n > 0 ? n : void 0;
}
function remoteIdOf(el) {
  if (!el) return void 0;
  const own = intDataset(el, "remoteId");
  if (own) return own;
  const card = el.closest ? el.closest("[data-remote-id]") : null;
  return card ? intDataset(card, "remoteId") : void 0;
}
function initProjectsActions() {
  delegateActions(/* @__PURE__ */ new Map([
    ["act_4", () => switchTab("dashboard")],
    ["act_13", () => switchTab("conexion")],
    ["act_79", () => createProject()],
    ["projects-new-project", () => showCreateProjectModal()],
    ["act_94", () => cancelGeneralInvite()],
    ["act_95", () => confirmGeneralInvite()],
    ["act_97", () => inviteToProject()],
    ["act_99", () => copyInviteLink()],
    ["act_101", () => confirmRevokeMember()],
    ["act_105", () => confirmMarkPersistent()],
    ["projects-open", (ev) => {
      const el = actionEl5(ev);
      if (el) {
        const id = intDataset(el, "projectId");
        if (id) openProjectTab(id, el.dataset.projectName || "");
      }
    }],
    ["projects-lock", (ev) => {
      const el = actionEl5(ev);
      if (el) lockProject2(intDataset(el, "projectId"), el);
    }],
    ["projects-force-sync", (ev) => {
      const el = actionEl5(ev);
      if (el) forceSyncProject2(intDataset(el, "projectId"));
    }],
    ["projects-open-folder", (ev) => {
      const el = actionEl5(ev);
      const id = intDataset(el, "projectId");
      if (el && id) openProjectFolder(id);
    }],
    ["projects-open-remote-folder", (ev) => {
      const el = actionEl5(ev);
      const id = remoteIdOf(el);
      if (el && id) openRemoteProjectFolder(id);
    }],
    ["projects-delete", () => deleteProject()],
    ["projects-exclusions", () => showExclusionsWindow()],
    ["projects-trash", () => showTrashWindow()],
    ["projects-persistent", (ev) => {
      const el = actionEl5(ev);
      if (el) showPersistentPanel(el.dataset.showMark === "1");
    }],
    ["projects-unmark-persistent", (ev) => {
      const el = actionEl5(ev);
      if (el) unmarkPersistent(el.dataset.attrPath || "");
    }],
    ["projects-refresh", () => refreshProject()],
    ["projects-invite", () => showInviteToProjectModal({
      getCurrentProject: () => currentProject,
      resetInviteKnownMember,
      trapFocus
    })],
    ["projects-open-changes", (ev) => {
      const el = actionEl5(ev);
      const id = intDataset(el, "projectId");
      if (el && id) dispatchOpenChanges(id, el.dataset.cambiosRole === "owner" ? "owner" : void 0);
    }],
    ["projects-crown", (ev) => {
      const el = actionEl5(ev);
      const id = intDataset(el, "projectId");
      if (el && id) dispatchCrownTransfer(id);
    }],
    ["projects-remote-review", (ev) => {
      const el = actionEl5(ev);
      const id = intDataset(el, "remoteId") || remoteIdOf(el);
      if (el && id) openRemoteChangesModal(id);
    }],
    ["projects-remote-push", (ev) => {
      const el = actionEl5(ev);
      const id = intDataset(el, "remoteId");
      if (el && id) pushRemoteChanges(id);
    }],
    ["projects-remote-pull", (ev) => {
      const el = actionEl5(ev);
      const id = intDataset(el, "remoteId");
      if (el && id) pullRemoteChanges(id);
    }],
    ["projects-remote-backup", (ev) => {
      const el = actionEl5(ev);
      const id = intDataset(el, "remoteId");
      if (el && id) showBackupWindow(id);
    }],
    ["projects-remote-relocate", (ev) => {
      const el = actionEl5(ev);
      const id = intDataset(el, "remoteId");
      if (el && id) void changeRemoteLocation(id);
    }],
    ["projects-remote-remove", (ev) => {
      const el = actionEl5(ev);
      const id = intDataset(el, "remoteId");
      if (el && id) void removeRemoteProject(id);
    }],
    ["projects-send-server", (ev) => {
      const el = actionEl5(ev);
      const id = intDataset(el, "projectId");
      if (el && id) sendToServer(id);
    }],
    ["projects-revoke-server", (ev) => {
      const el = actionEl5(ev);
      const id = intDataset(el, "projectId");
      if (el && id) revokeFromServer(id);
    }],
    ["projects-add-peer", (ev) => {
      const el = actionEl5(ev);
      if (el) addPeerAsContact(el);
    }],
    ["projects-toggle-contact-extra", (ev) => {
      const el = actionEl5(ev);
      if (el) toggleContactExtra(el.dataset.contactId || "", el);
    }],
    ["projects-revert-exclusion", (ev) => {
      const el = actionEl5(ev);
      const id = intDataset(el, "exclusionId");
      if (el && id) revertProjectExclusion(id);
    }],
    ["projects-restore-trash", (ev) => {
      const el = actionEl5(ev);
      const id = intDataset(el, "itemId");
      if (el && id) restoreTrashItem(id);
    }],
    ["projects-purge-trash", (ev) => {
      const el = actionEl5(ev);
      const id = intDataset(el, "itemId");
      if (el && id) purgeTrashItem(id);
    }],
    ["projects-create-snapshot", () => {
      createSnapshot();
    }],
    ["projects-restore-snapshot", (ev) => {
      const el = actionEl5(ev);
      if (el) restoreSnapshot(el.dataset.snapshotName || "");
    }],
    ["projects-delete-snapshot", (ev) => {
      const el = actionEl5(ev);
      if (el) deleteSnapshot(el.dataset.snapshotName || "");
    }]
  ]));
  document.addEventListener("espejo:load-dashboard", () => {
    loadDashboard().catch(() => {
    });
  });
  if (bulkSearchStarted) return;
  bulkSearchStarted = true;
  document.addEventListener("input", (ev) => {
    const t = ev && ev.target;
    const el = t && t.closest ? t.closest("[data-bulk-search]") : null;
    if (el) filesBulkSearch(el.dataset.tabId || activeTabId, t.value);
  });
  document.addEventListener("keydown", (ev) => {
    if (!ev || ev.key !== "Escape") return;
    const t = ev.target;
    const el = t && t.closest ? t.closest("[data-bulk-search]") : null;
    if (el) filesBulkSearchKey(ev, el.dataset.tabId || activeTabId);
  });
}

// web/static/features/network/relay.js
function buildRelayStatusHtml(relay) {
  if (!relay) return "";
  if (relay.running) {
    const pid = relay.pid ? " (pid " + relay.pid + ")" : "";
    const dash = relay.dashboard_port ? "http://127.0.0.1:" + relay.dashboard_port : "desactivado";
    let resolvedNote = "";
    if (relay.resolved_addrs && relay.resolved_addrs.length) {
      resolvedNote = '<div class="stat-label" style="color:#e6a23c;margin-top:var(--space-2);">Aviso DNS</div><div class="text-secondary" style="font-size:var(--fs-xs);">El dominio <code>' + relay.subdomain_host + "</code> resuelve a: <code>" + relay.resolved_addrs.join(", ") + '</code>.<br>Verifica que apunte al servidor de esta m\xE1quina (registro A/AAAA), si no los colaboradores no podr\xE1n llegar al relay.</div><div class="text-secondary" style="font-size:var(--fs-xs);margin-top:var(--space-1);">Comprueba que el wildcard (*.&lt;dominio&gt;) apunte tambi\xE9n a esta m\xE1quina y que los puertos 7000 y 80 est\xE9n abiertos en router/firewall: sin ellos los colaboradores no llegar\xE1n al relay.</div>';
    }
    return '<div class="stat-card"><div class="stat-label">Relay activo' + pid + '</div><div class="stat-value">' + relay.bind_addr + ":" + relay.bind_port + " &middot; vhost :" + relay.vhost_http_port + '</div><div class="text-secondary" style="font-size:var(--fs-xs);margin-top:var(--space-1);">Dominio base: <code>' + relay.subdomain_host + "</code><br>Token: <code>" + relay.token + "</code><br>Dashboard: " + dash + "</div>" + resolvedNote + "</div>";
  } else if (relay.enabled) {
    return '<div class="text-secondary" style="font-size:var(--fs-xs);">Relay configurado y pendiente de iniciar.</div>';
  }
  return "";
}
function renderRelay(relay) {
  const statusEl = document.getElementById("relay-status");
  const stopBtn = document.getElementById("relay-stop-btn");
  if (!statusEl || !relay) return;
  const prefill = !relay.running;
  const set = function(id, val) {
    if (!val) return;
    const el = document.getElementById(id);
    if (el && prefill) el.value = val;
  };
  set("relay-token", relay.token);
  set("relay-subdomain-host", relay.subdomain_host);
  set("relay-bind-addr", relay.bind_addr);
  set("relay-bind-port", relay.bind_port);
  set("relay-vhost-port", relay.vhost_http_port);
  set("relay-dashboard-port", relay.dashboard_port);
  if (stopBtn) stopBtn.style.display = relay.running ? "inline-block" : "none";
  statusEl.innerHTML = buildRelayStatusHtml(relay);
}
function buildRelayStartPayload({ token, host, bindAddr, bindPort, vhostPort, dashboardPort, allowPorts }) {
  return {
    relay_token: token,
    relay_subdomain_host: host,
    relay_bind_addr: bindAddr || "0.0.0.0",
    relay_bind_port: bindPort || 7e3,
    relay_vhost_http_port: vhostPort || 80,
    relay_dashboard_port: dashboardPort || 0,
    relay_allow_ports: allowPorts
  };
}
var WARN_RELAY_EXPOSE = "Este relay expone estos puertos a Internet. Solo contin\xFAa si sabes lo que haces.";
function buildRelayConfirmMessage({ bindAddr, bindPort, vhostPort, allowPorts }) {
  const ports = ["bind " + (bindAddr || "0.0.0.0") + ":" + (bindPort || 7e3), "vhost :" + (vhostPort || 80)];
  if (allowPorts) ports.push("adicionales: " + allowPorts);
  return WARN_RELAY_EXPOSE + " Puertos: " + ports.join(", ") + ".";
}

// web/static/features/network/status.js
function networkStatusText(mode, healthy) {
  switch (mode) {
    case "LAN":
      return healthy ? "Conectado (LAN)" : "Solo LAN (sin IP)";
    case "Tailcat":
      return healthy ? "Conectado (Tailcat)" : "Tailcat: Reconectando...";
    case "Relay":
      return healthy ? "Conectado (Relay)" : "Relay: Sin conexi\xF3n";
    default:
      return "Desconocido";
  }
}
function activeRouteView(data) {
  const route = data && data.active_route ? data.active_route : null;
  return {
    id: route && route.id ? String(route.id) : "unknown",
    state: route && route.state ? String(route.state) : "down",
    healthy: !!(route && route.healthy),
    label: route && route.label ? String(route.label) : "Desconocido",
    reason: route && route.reason ? String(route.reason) : ""
  };
}
function formatStatusLastCheck(iso) {
  const date = new Date(iso);
  return date.toLocaleString("es-ES");
}
var lastUnifiedStatus = null;
function getLastUnifiedStatus() {
  return lastUnifiedStatus;
}
function updateNetworkStatusIndicator(data) {
  const indicator = document.getElementById("net-status-indicator");
  const dot = document.getElementById("topbar-net-status-dot");
  const text = document.getElementById("topbar-net-status-text");
  if (!indicator || !dot || !text) return;
  indicator.classList.remove("lan", "tailcat", "relay", "error");
  const view = activeRouteView(data);
  const cssClass = ["lan", "tailcat", "relay"].includes(view.id) ? view.id : "error";
  indicator.classList.add(cssClass);
  text.innerHTML = escapeHtml(view.label);
  indicator.setAttribute("title", view.reason || view.label);
  lastUnifiedStatus = data;
}
var WARN_PLAIN_HTTP = "Est\xE1s en HTTP plano: cualquiera en tu red local puede leer el tr\xE1fico. Activa HTTPS en Configuraci\xF3n.";
var WARN_TUNNEL_CLEARTEXT = "T\xFAnel activo sin HTTPS: tus credenciales viajan en claro hasta el relay. Activa HTTPS.";
var WARN_DERP_LIMITED = "Conexi\xF3n Tailcat limitada (DERP con l\xEDmite): la velocidad puede ser baja. \xDAsalo para colaborar, no para video pesado.";
function isTlsInactive(tls) {
  return tls === false || tls === 0 || tls === "" || tls === "0" || tls === "false" || tls == null;
}
function tunnelServing(data) {
  return !!(data && (data.tunnel_url && data.tunnel_url !== "Waiting for tunnel URL..." || data.tailcat_enabled));
}
function showPlainHttpWarning(data) {
  const serving = tunnelServing(data) || !!(data && data.relay && data.relay.running);
  return isTlsInactive(data ? data.tls : void 0) && !serving;
}
function showTunnelCleartextWarning(data) {
  return tunnelServing(data) && isTlsInactive(data ? data.tls : void 0);
}
function showDerpLimitedWarning(data) {
  const err = data && data.tailcat_error ? String(data.tailcat_error) : "";
  return err !== "" && /derp|rate.?limit|l[ií]mite|retransm/i.test(err);
}
function paintSecurityWarnings(data) {
  const pairs = [
    ["warn-plain-http", WARN_PLAIN_HTTP, showPlainHttpWarning(data)],
    ["warn-tunnel-cleartext", WARN_TUNNEL_CLEARTEXT, showTunnelCleartextWarning(data)],
    ["warn-derp-limited", WARN_DERP_LIMITED, showDerpLimitedWarning(data)]
  ];
  const result2 = {};
  for (const [id, copy, visible] of pairs) {
    const box = typeof document !== "undefined" ? document.getElementById(id) : null;
    if (box) {
      box.hidden = !visible;
      if (visible) {
        const label = box.querySelector(".lan-mode-badge") || box;
        label.textContent = copy;
      }
    }
    result2[id] = visible;
  }
  return result2;
}

// web/static/features/network/network-polling.js
var readinessPollInterval = null;
var networkStatusPollInterval = null;
var dashboardPollInterval = null;
async function loadNetwork() {
  try {
    const response = await apiRaw("/api/network");
    const data = await response.json();
    const networkMode = data["mode"];
    const statusDot = document.getElementById("net-status-dot");
    const statusText = document.getElementById("net-status-text");
    if (statusDot) statusDot.className = "net-status-row-indicator ok";
    if (statusText) statusText.textContent = "Servidor activo";
    document.getElementById("net-lan-ip").textContent = data.lan_ip || "---";
    const urlEl = document.getElementById("net-external-url");
    if (data.external_url) {
      urlEl.innerHTML = `<a href="${data.external_url}" target="_blank" style="color:var(--accent)">${data.external_url}</a>`;
    } else {
      urlEl.textContent = "---";
    }
    const inviteHostInput = document.getElementById("lan-invite-host");
    if (inviteHostInput) {
      const saved = data.lan_invite_host || "";
      if (inviteHostInput.value !== saved || document.activeElement !== inviteHostInput) {
        inviteHostInput.value = saved;
      }
      const hint = document.getElementById("invite-host-hint");
      const dot = document.getElementById("invite-host-dot");
      if (hint) {
        const eff = data.invite_host ? data.invite_host : "";
        if (networkMode === "lan") {
          hint.textContent = saved ? `Puesto a mano: los colaboradores usan "${saved}".` : `Autom\xE1tico: ahora mismo "${eff}". Si usas Tailscale y necesitas una URL fija, escribe aqu\xED el hostname del tailnet (p.ej. maquina.tailnet.ts.net).`;
        } else {
          hint.textContent = "Solo aplica en modo LAN (sin t\xFAnel de internet activo).";
        }
        hint.style.color = "var(--text-secondary)";
      }
      if (dot) dot.className = saved ? "net-status-row-indicator ok" : "net-status-row-indicator";
    }
    const tcStatus = document.getElementById("net-tailcat-status-text");
    const tcAddr = document.getElementById("net-tailcat-addr");
    const tcBtn = document.getElementById("btn-toggle-tailcat");
    const tcHint = document.getElementById("net-tailcat-hint");
    if (tcStatus) {
      const tcOn = !!data.tailcat_enabled;
      tcStatus.textContent = tcOn ? "Activo" : data.tailcat_addr ? "Detenido (misma direcci\xF3n)" : "Inactivo";
      tcStatus.style.color = tcOn ? "var(--accent)" : "var(--text-secondary)";
    }
    if (tcAddr) tcAddr.value = data.tailcat_addr || "";
    if (tcBtn) {
      const tcOn = !!data.tailcat_enabled;
      tcBtn.textContent = tcOn ? "Detener" : "Iniciar";
      tcBtn.className = tcOn ? "btn btn-sm btn-danger net-internet-btn" : "btn btn-sm btn-primary net-internet-btn";
    }
    if (tcHint) {
      if (data.tailcat_error) {
        tcHint.textContent = "Error: " + data.tailcat_error;
        tcHint.style.color = "var(--danger, #f44336)";
      } else if (data.tailcat_addr) {
        tcHint.textContent = "Tailcat activo: la ruta se elige autom\xE1ticamente desde la invitaci\xF3n firmada.";
        tcHint.style.color = "var(--text-secondary)";
      } else {
        tcHint.textContent = "Crea un t\xFAnel Tailcat embebido (sin cuenta, sin instalaci\xF3n) para permitir la colaboraci\xF3n desde Internet.";
        tcHint.style.color = "var(--text-secondary)";
      }
    }
    const tlsDot = document.getElementById("tls-badge-dot");
    const tlsInline = document.getElementById("tls-badge-inline");
    if (data.tls) {
      if (tlsDot) tlsDot.className = "net-status-row-indicator ok";
      if (tlsInline) {
        tlsInline.textContent = "Activo";
        tlsInline.style.color = "var(--accent)";
      }
    } else {
      if (tlsDot) tlsDot.className = "net-status-row-indicator";
      if (tlsInline) {
        tlsInline.textContent = "Inactivo";
        tlsInline.style.color = "var(--text-secondary)";
      }
    }
    renderRelay(data.relay);
    paintSecurityWarnings(data);
  } catch (e) {
    console.error("Network error:", e);
  }
  loadTLSStatus();
  loadFirewallDiagnostics();
  loadReadiness();
  loadUnifiedStatus();
  loadContacts();
}
async function loadUnifiedStatus() {
  try {
    const response = await apiRaw("/api/network/status");
    const data = await response.json();
    updateNetworkStatusIndicator(data);
  } catch (e) {
    console.error("Unified status error:", e);
    const indicator = document.getElementById("net-status-indicator");
    if (indicator) {
      indicator.className = "net-status-indicator error";
      const dot = document.getElementById("topbar-net-status-dot");
      const text = document.getElementById("topbar-net-status-text");
      if (dot) dot.style.background = "var(--error)";
      if (text) {
        text.textContent = "Error de red";
        text.style.color = "var(--error)";
      }
    }
  }
}
function showNetworkStatusModal() {
  const data = getLastUnifiedStatus();
  if (!data) return;
  const modal = document.getElementById("network-status-modal");
  if (!modal) return;
  const active_route = data && data.active_route ? data.active_route : {};
  const modeEl = document.getElementById("net-modal-mode");
  const healthyEl = document.getElementById("net-modal-healthy");
  const lastCheckEl = document.getElementById("net-modal-lastcheck");
  const fallbacksEl = document.getElementById("net-modal-fallbacks");
  const detailsEl = document.getElementById("net-modal-details");
  if (modeEl) {
    modeEl.textContent = escapeHtml(active_route.label || "Desconocido");
    if (active_route.reason) modeEl.title = escapeHtml(active_route.reason);
  }
  if (healthyEl) {
    healthyEl.textContent = data.healthy ? "Saludable" : "Con problemas";
    healthyEl.style.color = data.healthy ? "var(--success)" : "var(--error)";
  }
  if (lastCheckEl) {
    lastCheckEl.textContent = formatStatusLastCheck(data.last_check);
  }
  if (fallbacksEl) fallbacksEl.textContent = data.fallback_count ?? 0;
  if (detailsEl) {
    const reason = active_route.reason || "";
    detailsEl.textContent = reason;
    detailsEl.style.display = reason ? "block" : "none";
  }
  modal.classList.add("active");
  trapFocus(modal);
}
async function refreshNetworkStatus() {
  await loadUnifiedStatus();
  showToast("Estado actualizado", "info");
}
async function forceNetworkReconnect() {
  try {
    await networkAction("stop");
    showToast("T\xFAnel desconectado: ahora se usa la ruta LAN. Para volver a Internet, inicia el t\xFAnel desde Conexi\xF3n.", "info");
    await loadUnifiedStatus();
  } catch (e) {
    showToast("Error al desconectar el t\xFAnel", "error");
  }
}
async function loadTLSStatus() {
  try {
    let setTLS = function(ok) {
      if (badge) {
        badge.textContent = ok ? "TLS: \u2705" : "TLS: \u274C";
        badge.style.background = ok ? "rgba(76,175,80,0.2)" : "rgba(244,67,54,0.2)";
        badge.style.color = ok ? "#4caf50" : "#f44336";
        badge.style.border = ok ? "1px solid #4caf50" : "1px solid #f44336";
      }
      if (badgeInline) {
        badgeInline.textContent = ok ? "Activo" : "Inactivo";
        badgeInline.style.color = ok ? "var(--success, #4caf50)" : "var(--danger, #f44336)";
      }
      if (ok) {
        if (regenBtn) regenBtn.classList.remove("u-js-hidden");
        regenBtn.style.display = "";
        if (dlBtn) dlBtn.classList.remove("u-js-hidden");
        dlBtn.style.display = "";
        if (customDiv) customDiv.style.display = "block";
      }
    };
    const badge = document.getElementById("tls-badge");
    const badgeInline = document.getElementById("tls-badge-inline");
    const regenBtn = document.getElementById("btn-tls-regenerate");
    const dlBtn = document.getElementById("btn-tls-download-ca");
    const customDiv = document.getElementById("tls-custom-certs");
    try {
      const caResp = await apiRaw("/api/cert/ca");
      if (caResp.status === 404) {
        setTLS(false);
      } else {
        setTLS(caResp.ok);
      }
    } catch (_) {
      setTLS(false);
    }
  } catch (_) {
  }
}
async function regenerateTLSCert() {
  if (!await ConfirmationModal.show("\xBFRegenerar certificado TLS autofirmado? Esto invalidar\xE1 el certificado actual.")) return;
  const btn = document.getElementById("btn-tls-regenerate");
  const orig = btn.textContent;
  btn.textContent = "Regenerando...";
  btn.disabled = true;
  try {
    const resp = await apiRaw("/api/network/tls/regenerate", { method: "POST" });
    if (resp.ok) {
      showToast("Certificado TLS regenerado", "success");
      loadTLSStatus();
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast("Error: " + (err.error || "desconocido"), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  } finally {
    btn.textContent = orig;
    btn.disabled = false;
  }
}
async function downloadCACert() {
  try {
    const resp = await apiRaw("/api/cert/ca");
    if (!resp.ok) {
      if (resp.status === 404) {
        showToast("CA no disponible (TLS deshabilitado)", "info");
        return;
      }
      throw new Error("No se pudo descargar CA");
    }
    const blob = await resp.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = "ca.pem";
    a.click();
    URL.revokeObjectURL(url);
    showToast("CA descargado como ca.pem", "success");
  } catch (e) {
    showToast("Error descargando CA: " + e.message, "error");
  }
}
async function saveCustomTLSCerts(btnEl) {
  const cert = document.getElementById("tls-cert-input").value.trim();
  const key = document.getElementById("tls-key-input").value.trim();
  if (!cert || !key) {
    showToast("Certificado y clave son requeridos", "warning");
    return;
  }
  if (!cert.includes("-----BEGIN CERTIFICATE-----")) {
    showToast("El certificado debe comenzar con -----BEGIN CERTIFICATE-----", "warning");
    return;
  }
  if (!key.includes("-----BEGIN PRIVATE KEY-----") && !key.includes("-----BEGIN RSA PRIVATE KEY-----")) {
    showToast("La clave privada debe comenzar con -----BEGIN PRIVATE KEY----- o -----BEGIN RSA PRIVATE KEY-----", "warning");
    return;
  }
  const btn = btnEl || null;
  const orig = btn ? btn.textContent : "";
  if (btn) {
    btn.textContent = "Guardando...";
    btn.disabled = true;
  }
  try {
    const resp = await apiRaw("/api/network/tls/custom", {
      method: "PUT",
      body: JSON.stringify({ cert_pem: cert, key_pem: key })
    });
    if (resp.ok) {
      showToast("Certificados personalizados guardados. Reinicia el servidor para aplicar.", "success");
    } else {
      const err = await resp.json().catch(() => ({}));
      showToast("Error: " + (err.error || "No se pudo guardar"), "error");
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
  } finally {
    if (btn) {
      btn.textContent = orig;
      btn.disabled = false;
    }
  }
}
async function loadFirewallDiagnostics() {
  try {
    const resp = await apiRaw("/api/network/firewall-status");
    if (!resp.ok) return;
    const d = await resp.json();
    const rulesEl = document.getElementById("diag-firewall-rules");
    const profileEl = document.getElementById("diag-network-profile");
    const elevEl = document.getElementById("diag-elevated");
    const discEl = document.getElementById("diag-discovery");
    const hintEl = document.getElementById("firewall-hint");
    if (rulesEl) rulesEl.textContent = d.rules_exist ? "Reglas OK" : "Sin reglas";
    if (profileEl) {
      if (d.network_profile === "private") profileEl.textContent = "Privada (OK)";
      else if (d.network_profile === "public") profileEl.textContent = "P\xFAblica (puede bloquear)";
      else if (d.network_profile === "domain") profileEl.textContent = "Dominio";
      else profileEl.textContent = d.network_profile || "Desconocido";
      profileEl.style.color = d.network_profile === "private" ? "var(--success, #4caf50)" : "var(--warning, #ff9800)";
    }
    if (elevEl) {
      elevEl.textContent = d.is_elevated ? "Admin (OK)" : "No admin";
      elevEl.style.color = d.is_elevated ? "var(--success, #4caf50)" : "var(--danger, #ef5350)";
    }
    if (discEl) discEl.textContent = "Activo (multi cast + broadcast + HTTP)";
    if (hintEl) {
      if (!d.rules_exist && d.is_elevated) {
        hintEl.innerHTML = 'Pulsa "Agregar Regla Firewall" para permitir conexiones entrantes.';
      } else if (!d.rules_exist && !d.is_elevated) {
        hintEl.innerHTML = 'No tienes permisos de admin. Opciones:<br>1. Cierra el programa, haz clic derecho &gt; "Ejecutar como administrador" y pulsa el bot\xF3n.<br>2. O manualmente en cmd como admin: <code>netsh advfirewall firewall add rule name=EspejoSync dir=in action=allow protocol=tcp localport=' + d.port + ' program="' + (d.exe_path || "C:\\ruta\\espejosync.exe") + '"</code>';
      } else if (d.rules_exist) {
        hintEl.innerHTML = 'Firewall configurado correctamente. Si el colaborador no conecta, revisa que ambos est\xE9n en la misma red y que la red sea "Privada".';
      }
    }
  } catch (e) {
    console.error("Firewall diag error:", e);
  }
}
var READINESS_CHECK_LABELS = {
  tls_active: "TLS activo",
  ca_installed: "Certificado CA instalado",
  firewall_rules_exist: "Reglas de firewall",
  invite_url_ok: "Enlace de invitaci\xF3n",
  lan_ip: "IP local visible",
  domain_configured: "Dominio propio configurado",
  domain_expiring: "Dominio por renovar (< 120 d\xEDas)",
  domain_expired: "Dominio expirado",
  frp_port_ok: "Puerto 7000 accesible",
  frp_port_fail: "Puerto 7000 no accesible",
  // 18-03 (D-18-11): Cloudflare credential chip labels — fed by the
  // cf_credentials_valid payload built in 18-02 (validateCredentialsJSON).
  cf_credentials_ok: "Credenciales v\xE1lidas",
  cf_credentials_missing: "Falta credentials.json"
};
function computeReadinessSummary(d) {
  const checks = {
    tls_active: !!d.tls_active,
    ca_installed: !!(d.ca_installed || d.ca_status === "skipped"),
    firewall_rules_exist: !!(d.firewall_rules_exist || !d.is_elevated),
    invite_url_ok: !!d.invite_url_ok,
    lan_ip: !!d.lan_ip,
    // 16-05 (OQ-13): informational expiry checks (never block ready)
    domain_expiring: !!d.tunnel_hostname_expiring,
    domain_expired: !!d.tunnel_hostname_expired
  };
  let domainConfigured = !d.tunnel_hostname_expired && (!!(d.tunnel_hostname && d.tunnel_hostname.length > 0) || !!(d.tunnel_active && d.tunnel_url && d.tunnel_hostname && d.tunnel_url.includes(d.tunnel_hostname)));
  if (d.tunnel_provider === "frp" && d.require_frp_port_check && d.frp_port_accessible === false) {
    domainConfigured = false;
  }
  checks.domain_configured = domainConfigured;
  checks.frp_port = d.tunnel_provider !== "frp" || d.frp_port_accessible !== false;
  checks.cf_credentials = d.tunnel_provider !== "cloudflared" || d.cf_credentials_valid === true;
  const blocked = [];
  if (!(!d.tls_active || d.ca_installed || d.ca_status === "skipped")) blocked.push("ca_installed");
  if (!(d.firewall_rules_exist || !d.is_elevated)) blocked.push("firewall_rules_exist");
  if (!d.invite_url_ok) blocked.push("invite_url_ok");
  if (!d.lan_ip) blocked.push("lan_ip");
  return {
    ready: !!d.ready,
    checks,
    blocked,
    missing: blocked.map((key) => READINESS_CHECK_LABELS[key] || key)
  };
}
function readinessCaLabel(status) {
  switch (status) {
    case "installed":
      return "instalado";
    case "skipped":
      return "no aplica";
    case "failed":
      return "fall\xF3 \u2014 reintentar";
    case "installing":
      return "instalando\u2026";
    default:
      return "";
  }
}
async function loadReadiness(force = false) {
  try {
    const url = force ? "/api/network/readiness?force=true" : "/api/network/readiness";
    const resp = await apiRaw(url);
    if (!resp.ok) {
      const summary2 = document.getElementById("readiness-summary");
      if (summary2) summary2.textContent = "No se pudo comprobar el estado";
      return;
    }
    const d = await resp.json();
    const title = document.getElementById("readiness-title");
    const summary = document.getElementById("readiness-summary");
    if (title) {
      if (d.ready) {
        title.textContent = "Listo para colaborar";
        title.style.color = "var(--success, #4caf50)";
      } else {
        title.textContent = "Faltan pasos";
        title.style.color = "var(--error, #ef4444)";
      }
    }
    const { checks, missing } = computeReadinessSummary(d);
    document.querySelectorAll("#readiness-checks li[data-check]").forEach((li) => {
      const key = li.dataset.check;
      const ok = checks[key] === true;
      li.classList.toggle("ok", ok);
      li.classList.toggle("missing", !ok);
    });
    const caDetail = document.getElementById("readiness-ca-detail");
    if (caDetail) caDetail.textContent = readinessCaLabel(d.ca_status);
    if (summary) {
      if (d.ready) {
        summary.textContent = "El nodo puede recibir colaboraciones.";
      } else if (missing.length > 0) {
        summary.textContent = "Falta: " + missing.join(", ") + ".";
      } else {
        summary.textContent = "Reinicia EspejoSync para aplicar el cambio de HTTPS.";
      }
    }
    const toggleRow = document.getElementById("tls-toggle-row");
    const enableBtn = document.getElementById("btn-tls-enable");
    const disableBtn = document.getElementById("btn-tls-disable");
    const restartBadge = document.getElementById("tls-restart-badge");
    if (toggleRow && enableBtn && disableBtn) {
      toggleRow.hidden = false;
      const pending = !!d.tls_pending_restart;
      if (restartBadge) restartBadge.hidden = !pending;
      enableBtn.style.display = pending || d.tls_active ? "none" : "";
      disableBtn.style.display = pending || !d.tls_active ? "none" : "";
    }
    const adminHint = document.getElementById("readiness-admin-hint");
    if (adminHint) {
      const showHint = !d.firewall_rules_exist && !d.is_elevated;
      adminHint.hidden = !showHint;
      if (showHint) {
        adminHint.textContent = 'Las reglas de firewall no se aplicaron autom\xE1ticamente: ejecuta la app como administrador o usa "Agregar Regla Firewall".';
      } else {
        adminHint.textContent = "";
      }
    }
    const fwAttempt = document.getElementById("readiness-fw-attempt");
    if (fwAttempt) {
      const fwText = {
        ok: "Firewall configurado autom\xE1ticamente.",
        needs_admin: "El setup autom\xE1tico de firewall requiere permisos de administrador.",
        error: "El intento autom\xE1tico de configurar el firewall fall\xF3. Agrega la regla manualmente."
      }[d.firewall_setup_result];
      const showFw = d.firewall_setup_result === "ok" || d.firewall_setup_result === "needs_admin" || d.firewall_setup_result === "error";
      fwAttempt.hidden = !showFw;
      fwAttempt.textContent = showFw ? fwText : "";
      if (showFw) {
        fwAttempt.style.color = d.firewall_setup_result === "ok" ? "var(--success, #4caf50)" : "var(--warning, #fbbf24)";
      } else {
        fwAttempt.style.color = "";
      }
    }
  } catch (e) {
    console.error("Readiness error:", e);
  }
}
async function networkAction(action, config = null) {
  try {
    const options = { method: "POST" };
    if (config) {
      options.body = JSON.stringify(config);
    }
    const response = await apiRaw(`/api/network/?action=${action}`, options);
    if (response.ok) {
      const data = await response.json().catch(() => ({}));
      await loadNetwork();
      if (action === "tls_enable" || action === "tls_disable") {
        if (data.restart_required) {
          showToast(data.message || (action === "tls_enable" ? "HTTPS se activar\xE1 al reiniciar EspejoSync." : "HTTPS se desactivar\xE1 al reiniciar EspejoSync."), "info");
        } else {
          showToast(data.message || "Configuraci\xF3n HTTPS actualizada.", "success");
        }
        loadReadiness();
      } else if (action === "lan") {
        if (data.external_url) {
          showToast(`Modo LAN (por defecto). Tu URL para compartir:
${data.external_url}`, "info");
        }
      } else if (action === "firewall") {
        if (data.needs_admin) {
          const hint = data.hint || "Ejecuta como administrador y vuelve a intentarlo.";
          showToast("No se pudieron agregar las reglas de firewall:\n\n" + hint, "warning");
        } else {
          showToast(data.message || `Regla de firewall agregada en el puerto ${data.port}.
El colaborador ya deber\xEDa poder conectarse.`, "success");
        }
        loadFirewallDiagnostics();
      } else if (action === "stop") {
        showToast("Tunnel detenido. Has vuelto a modo LAN.", "info");
      } else if (action === "internet" && data.tunnel_url === "Waiting for tunnel URL...") {
        showToast("Tunnel iniciado. Esperando la URL (puede tardar unos segundos)... vuelve a la pestana Red en unos instantes.", "info");
      } else if (action === "internet" && data.tunnel_kind === "named" && data.tunnel_url) {
        showToast(`T\xFAnel nombrado iniciado: ${data.tunnel_url}`, "success");
      } else if (action === "frp" && data.tunnel_url === "Waiting for tunnel URL...") {
        showToast("FRP tunnel iniciado. Esperando la URL del servidor...", "info");
      } else if (action === "named_tunnel") {
        showToast(data.message || "T\xFAnel nombrado guardado. Ya puedes pulsar Exponer servidor.", "success");
      } else if (action === "clear_named_tunnel") {
        showToast("Volviste al t\xFAnel quick (URL aleatoria trycloudflare.com)", "info");
      } else if (action === "relay") {
        showToast("Relay iniciado. Comparte token y dominio base con tus colaboradores.", "success");
      } else if (action === "relay_stop") {
        showToast("Relay detenido.", "info");
      } else if (action === "set_lan_invite_host") {
        showToast(data.message || "Host de invitaci\xF3n actualizado.", data.lan_invite_host ? "success" : "info");
      } else if (action === "tailcat") {
        showToast("T\xFAnel Tailcat iniciado. La direcci\xF3n se incluye en las nuevas invitaciones.", "success");
      } else if (action === "tailcat_stop") {
        showToast("T\xFAnel Tailcat detenido (la direcci\xF3n sigue siendo la misma para los colaboradores).", "info");
      }
      return true;
    } else {
      let errMsg = "Error de red";
      let hint = "";
      try {
        const err = await response.json();
        errMsg = err.error || errMsg;
        if (err.output) errMsg += "\n\n" + err.output;
        if (err.hint) hint = err.hint;
      } catch (_) {
      }
      let alertMsg = errMsg;
      if (hint) alertMsg += "\n\n\u2192 " + hint;
      showToast(alertMsg, "error");
      return false;
    }
  } catch (e) {
    showToast("Error de conexi\xF3n: " + e.message, "error");
    return false;
  }
}
async function saveLanInviteHost() {
  const host = document.getElementById("lan-invite-host")?.value?.trim().toLowerCase().replace(/\.$/, "") || "";
  return await networkAction("set_lan_invite_host", { host });
}
async function toggleTailcat() {
  const btn = document.getElementById("btn-toggle-tailcat");
  const stopping = btn && btn.textContent.trim() === "Detener";
  return await networkAction(stopping ? "tailcat_stop" : "tailcat");
}
function copyTailcatAddr() {
  const input = document.getElementById("net-tailcat-addr");
  if (!input || !input.value) {
    showToast("Sin direcci\xF3n tailcat", "warning");
    return;
  }
  copyToClipboard(input.value).then(() => showToast("Direcci\xF3n tailcat copiada", "success")).catch(() => showToast("No se pudo copiar la direcci\xF3n tailcat", "error"));
}
function startReadinessPolling() {
  if (readinessPollInterval) clearInterval(readinessPollInterval);
  readinessPollInterval = setInterval(() => {
    if (activeTabId === "conexion") {
      loadReadiness().catch(() => {
      });
    }
  }, 5e3);
}
function startNetworkStatusPolling() {
  if (networkStatusPollInterval) clearInterval(networkStatusPollInterval);
  networkStatusPollInterval = setInterval(() => {
    loadUnifiedStatus().catch(() => {
    });
  }, 1e4);
}
function stopNetworkStatusPolling() {
  if (networkStatusPollInterval) {
    clearInterval(networkStatusPollInterval);
    networkStatusPollInterval = null;
  }
}
function startDashboardPolling() {
  if (dashboardPollInterval) clearInterval(dashboardPollInterval);
  dashboardPollInterval = setInterval(() => {
    if (activeTabId === "dashboard" || activeTabId === "conexion") {
      loadDashboard().catch(() => {
      });
      document.dispatchEvent(new CustomEvent("espejo:load-incoming-shares"));
    }
  }, 1e4);
}
function stopDashboardPolling() {
  if (dashboardPollInterval) {
    clearInterval(dashboardPollInterval);
    dashboardPollInterval = null;
  }
}

// web/static/features/network/network-actions.js
function initNetworkActions() {
  delegateActions(/* @__PURE__ */ new Map([
    ["act_5", () => showNetworkStatusModal()],
    ["act_27", () => copyTailcatAddr()],
    ["act_28", () => toggleTailcat()],
    ["act_52", () => saveLanInviteHost()],
    ["act_53", () => networkAction("firewall")],
    ["act_54", () => regenerateTLSCert()],
    ["act_55", () => downloadCACert()],
    ["act_56", () => networkAction("tls_enable")],
    ["act_57", () => networkAction("tls_disable")],
    ["act_58", (ev) => saveCustomTLSCerts(ev && ev.target)],
    ["act_120", () => refreshNetworkStatus()],
    ["act_121", () => forceNetworkReconnect()],
    ["act_123", () => closeModal("network-status-modal")]
  ]));
}

// web/static/features/users/users-actions.js
function actionEl6(ev) {
  const t = ev && ev.target;
  return t && t.closest ? t.closest("[data-action]") : null;
}
function intDataset2(el, key) {
  const n = parseInt(el && el.dataset ? el.dataset[key] : "", 10);
  return Number.isInteger(n) && n > 0 ? n : void 0;
}
function initUsersActions() {
  delegateActions(/* @__PURE__ */ new Map([
    ["act_2", () => {
      lock();
      closeMobileUserMenu();
    }],
    ["act_10", () => {
      closeDropdown("new-project-dropdown");
      showAddContactDidModal();
    }],
    ["act_15", () => showContactShareModal()],
    ["act_24", () => showContactShareModal()],
    ["act_30", () => loadContacts()],
    ["act_77", () => createUser()],
    ["act_83", () => submitAddContactDid()],
    // Checkbox: the real ev.target carries checked (single change
    // dispatch via the helper guard, exactly as the central entry did).
    ["act_90", (ev) => toggleContactShareOptIn(ev && ev.target ? ev.target.checked : false)],
    ["act_92", () => generateContactLink()],
    ["act_93", () => copyContactLink()],
    ["user-delete", (ev) => {
      const el = actionEl6(ev);
      const id = intDataset2(el, "userId");
      if (el && id) deleteUser(id);
    }],
    ["contact-delete-mutual", (ev) => {
      const el = actionEl6(ev);
      const id = intDataset2(el, "contactId");
      if (el && id) deleteContactMutual(id);
    }],
    ["contact-edit", (ev) => {
      const el = actionEl6(ev);
      const id = intDataset2(el, "contactId");
      if (el && id) editContactName(id, el);
    }],
    ["contact-save", (ev) => {
      const el = actionEl6(ev);
      const id = intDataset2(el, "contactId");
      if (el && id) saveContactName(id, el);
    }],
    ["contact-cancel", (ev) => {
      const el = actionEl6(ev);
      const id = intDataset2(el, "contactId");
      if (el && id) cancelContactEdit(id, el);
    }],
    ["contact-alerts", (ev) => {
      if (ev && typeof ev.stopPropagation === "function") ev.stopPropagation();
      const el = actionEl6(ev);
      if (!el) return;
      const remoteUserId = parseInt(el.dataset.remoteUserId || "", 10) || 0;
      document.dispatchEvent(new CustomEvent("espejo:open-contact-alerts", { detail: { remoteUserId, btnId: el.id || "" } }));
    }]
  ]));
}

// web/static/core/view-loader.js
var VIEW_URLS = {
  dashboard: "/static/views/dashboard.html",
  conexion: "/static/views/conexion.html",
  actividad: "/static/views/actividad.html"
};
var boundRoots = /* @__PURE__ */ new WeakSet();
function bindActions(root) {
  if (!root || boundRoots.has(root)) return root;
  root.querySelectorAll("[data-action]").forEach((el) => {
    if (!el.dataset.action) console.warn("[view-loader] empty data-action:", el);
  });
  root.querySelectorAll("[id]").forEach((el) => {
    const sameId = document.querySelectorAll('[id="' + el.id + '"]');
    if (sameId.length > 1) console.warn("[view-loader] duplicate id after mount:", el.id);
  });
  boundRoots.add(root);
  return root;
}
async function loadViews() {
  for (const [name, url] of Object.entries(VIEW_URLS)) {
    const mount = document.querySelector('[data-view-mount="' + name + '"]');
    if (!mount) throw new Error("view mount missing: " + name);
    const resp = await fetch(url, { credentials: "same-origin" });
    if (!resp.ok) throw new Error("view fragment failed: " + url + " (" + resp.status + ")");
    mount.innerHTML = await resp.text();
    bindActions(mount);
  }
}

// web/static/app.js
document.addEventListener("click", (ev) => dispatchDomEvent(ev, DOM_ACTIONS));
document.addEventListener("change", (ev) => dispatchDomEvent(ev, DOM_ACTIONS));
initFilesActions();
initProjectsActions();
initNetworkActions();
initUsersActions();
initTransferActions();
initSyncActions();
initServerActions();
initUiMiscActions();
initMembersTrash();
installCloseGuard();
document.addEventListener("espejo:load-connections-data", () => {
  loadNetwork();
  loadAcercaDe();
  loadIdentityCard();
  loadContacts();
  loadIncomingShares().catch(() => {
  });
});
pendingSharesStore.subscribe((p) => renderPendingSharesInConexiones(p));
pendingSharesStore.subscribe((p) => renderPendingProjectShares(p));
window.addEventListener("error", (e) => {
  console.error("Uncaught error:", e.error || e.message);
  showToast("Error JS: " + (e.error && e.error.message || e.message), "error");
});
window.addEventListener("unhandledrejection", (e) => {
  console.error("Unhandled rejection:", e.reason);
  showToast("Error JS: " + (e.reason && e.reason.message || String(e.reason)), "error");
});
document.addEventListener("DOMContentLoaded", async () => {
  const tabBar = document.getElementById("tab-bar");
  if (tabBar) {
    tabBar.addEventListener("keydown", (e) => {
      if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(e.key)) return;
      const tabs = Array.from(tabBar.querySelectorAll('.tab[role="tab"]'));
      const current = e.target.closest('.tab[role="tab"]');
      if (!tabs.length || !current) return;
      const i = tabs.indexOf(current);
      let next = i;
      if (e.key === "ArrowRight") next = (i + 1) % tabs.length;
      else if (e.key === "ArrowLeft") next = (i - 1 + tabs.length) % tabs.length;
      else if (e.key === "Home") next = 0;
      else if (e.key === "End") next = tabs.length - 1;
      e.preventDefault();
      const target = tabs[next];
      target.focus();
      switchTab(target.dataset.tab);
    });
  }
  await waitForBackendReady();
  try {
    const resp = await fetch("/api/gate/status", { credentials: "same-origin" });
    const status = await resp.json();
    if (!status.unlocked) {
      window.location.href = "/gate";
      return;
    }
  } catch (e) {
    window.location.href = "/gate";
    return;
  }
  if (!checkAuth()) return;
  setupDropdowns();
  setupFileExplorer();
  await loadViews();
  bindActions(document.getElementById("main-content"));
  await seedTransferPollingFromRemoteProjects();
  mountAppExtensionRulesSetting();
  bindParkingCleanup();
  await syncServerMode();
  loadUnifiedStatus().catch(() => {
  });
  const initialTab = loadTabs();
  const savedActive = localStorage.getItem("espejosync_active_tab");
  switchTab(savedActive || "dashboard");
  startReadinessPolling();
  startNetworkStatusPolling();
  startDashboardPolling();
  initConflictModalDelegation();
});
document.addEventListener("espejo:toast", (ev) => {
  const detail = ev && ev.detail ? ev.detail : {};
  if (detail.message) showToast(detail.message, detail.type || "info");
});
document.addEventListener("espejo:close-changes", () => {
  closeChangesModal();
});
document.addEventListener("espejo:refresh-surfaces", async (ev) => {
  const surfaces = ev && ev.detail && ev.detail.surfaces || [];
  try {
    for (const surface of surfaces) {
      if (surface === "dashboard" && typeof loadDashboard === "function") await loadDashboard();
      else if (surface === "remote" && typeof loadRemoteProjects === "function") await loadRemoteProjects();
      else if (surface === "files" && typeof filesLoadDir === "function") filesLoadDir();
    }
  } catch (e) {
    console.error("post-action refresh failed:", e);
  }
});
export {
  decodeBase64Url,
  encodeBase64Url,
  parseContactLink
};
/*! Bundled license information:

@noble/ed25519/index.js:
  (*! noble-ed25519 - MIT License (c) 2019 Paul Miller (paulmillr.com) *)
*/
//# sourceMappingURL=app.js.map
