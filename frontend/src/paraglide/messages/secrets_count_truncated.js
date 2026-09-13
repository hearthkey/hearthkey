/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ limit: NonNullable<unknown> }} Secrets_Count_TruncatedInputs */

const en_secrets_count_truncated = /** @type {(inputs: Secrets_Count_TruncatedInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`${i?.limit}+ keys`)
};

const en_xa2_secrets_count_truncated = /** @type {(inputs: Secrets_Count_TruncatedInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[${i?.limit}+ ķèýš ъеz]`)
};

/**
* | output |
* | --- |
* | "{limit}+ keys" |
*
* @param {Secrets_Count_TruncatedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_count_truncated = /** @type {((inputs: Secrets_Count_TruncatedInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Count_TruncatedInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_count_truncated(inputs)
	return en_secrets_count_truncated(inputs)
});