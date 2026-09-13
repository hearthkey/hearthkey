/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ version: NonNullable<unknown> }} Secrets_Version_ShortInputs */

const en_secrets_version_short = /** @type {(inputs: Secrets_Version_ShortInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`v${i?.version}`)
};

const en_xa2_secrets_version_short = /** @type {(inputs: Secrets_Version_ShortInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[ѵ${i?.version}]`)
};

/**
* | output |
* | --- |
* | "v{version}" |
*
* @param {Secrets_Version_ShortInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_version_short = /** @type {((inputs: Secrets_Version_ShortInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Version_ShortInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_version_short(inputs)
	return en_secrets_version_short(inputs)
});