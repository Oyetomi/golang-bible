/**
 * One file in the ustar format, which every tar program reads: a 512-byte
 * header, then the contents padded to a multiple of 512. There is no date and
 * no owner in the header, so the same file always gives the same bytes.
 *
 * @param {string} name
 * @param {Buffer} data
 * @returns {Buffer[]}
 */
export function ustarEntry(name, data) {
  const path = splitPath(name);
  const header = Buffer.alloc(512);
  const octal = (/** @type {number} */ value, /** @type {number} */ length) => value.toString(8).padStart(length - 1, "0") + "\0";
  path.name.copy(header, 0);
  header.write(octal(0o644, 8), 100);
  header.write(octal(0, 8), 108); // owner
  header.write(octal(0, 8), 116); // group
  header.write(octal(data.length, 12), 124);
  header.write(octal(0, 12), 136); // date
  header.write("0", 156); // a regular file
  header.write("ustar\0" + "00", 257);
  path.prefix.copy(header, 345);
  header.fill(" ", 148, 156); // the checksum is counted with its own field blank
  const checksum = header.reduce((sum, byte) => sum + byte, 0);
  header.write(checksum.toString(8).padStart(6, "0") + "\0 ", 148);
  return [header, data, Buffer.alloc((512 - (data.length % 512)) % 512)];
}

/**
 * The name field holds 100 bytes. A longer path is cut at a slash: the folders
 * before it go into the prefix field, which holds 155 bytes, and tar puts the
 * slash back. The first slash that leaves a short enough name gives the
 * shortest prefix, so if that one doesn't fit, none does.
 *
 * @param {string} name
 */
function splitPath(name) {
  const bytes = Buffer.from(name);
  if (bytes.length <= 100) return { name: bytes, prefix: Buffer.alloc(0) };
  const cut = bytes.indexOf("/", bytes.length - 101);
  if (cut < 1 || cut > 155 || cut === bytes.length - 1) {
    throw new Error(`This path doesn't fit in a ustar header (100 bytes after a slash, 155 before it): ${name}`);
  }
  return { name: bytes.subarray(cut + 1), prefix: bytes.subarray(0, cut) };
}
