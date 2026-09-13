/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ max: NonNullable<unknown> }} Secrets_Key_Too_LongInputs */

const en_secrets_key_too_long = /** @type {(inputs: Secrets_Key_Too_LongInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`Keys are at most ${i?.max} characters.`)
};

const en_xa2_secrets_key_too_long = /** @type {(inputs: Secrets_Key_Too_LongInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Ķèýš àŕè àť ɱòšť ${i?.max} çĥàŕàçťèŕš. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Keys are at most {max} characters." |
*
* @param {Secrets_Key_Too_LongInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_key_too_long = /** @type {((inputs: Secrets_Key_Too_LongInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Key_Too_LongInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_key_too_long(inputs)
	return en_secrets_key_too_long(inputs)
});