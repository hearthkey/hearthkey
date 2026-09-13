/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Field_Comment_HintInputs */

const en_secrets_field_comment_hint = /** @type {(inputs: Secrets_Field_Comment_HintInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`optional`)
};

const en_xa2_secrets_field_comment_hint = /** @type {(inputs: Secrets_Field_Comment_HintInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[òþťìòñàł ъеz]`)
};

/**
* | output |
* | --- |
* | "optional" |
*
* @param {Secrets_Field_Comment_HintInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_field_comment_hint = /** @type {((inputs?: Secrets_Field_Comment_HintInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Field_Comment_HintInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_field_comment_hint(inputs)
	return en_secrets_field_comment_hint(inputs)
});