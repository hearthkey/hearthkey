/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ example: NonNullable<unknown> }} Secrets_IntroInputs */

const en_secrets_intro = /** @type {(inputs: Secrets_IntroInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`Every key holds one value, a comment and the history of the values before it. Group keys with slashes, as in <code>${i?.example}</code>; identities are given prefixes to read, and the CLI turns a prefix into environment variables.`)
};

const en_xa2_secrets_intro = /** @type {(inputs: Secrets_IntroInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Èѵèŕý ķèý ĥòłðš òñè ѵàłùè, à çòɱɱèñť àñð ťĥè ĥìšťòŕý òƒ ťĥè ѵàłùèš ƀèƒòŕè ìť. Ĝŕòùþ ķèýš ŵìťĥ šłàšĥèš, àš ìñ <code>${i?.example}</code>; ìðèñťìťìèš àŕè ĝìѵèñ þŕèƒìҳèš ťò ŕèàð, àñð ťĥè ÇŁÌ ťùŕñš à þŕèƒìҳ ìñťò èñѵìŕòñɱèñť ѵàŕìàƀłèš. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Every key holds one value, a comment and the history of the values before it. Group keys with slashes, as in <code>{example}</code>; identities are given pre..." |
*
* @param {Secrets_IntroInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_intro = /** @type {((inputs: Secrets_IntroInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_IntroInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_intro(inputs)
	return en_secrets_intro(inputs)
});