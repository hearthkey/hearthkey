/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Field_CommentInputs */

const en_secrets_field_comment = /** @type {(inputs: Secrets_Field_CommentInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Comment`)
};

const en_xa2_secrets_field_comment = /** @type {(inputs: Secrets_Field_CommentInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Çòɱɱèñť ъеz]`)
};

/**
* | output |
* | --- |
* | "Comment" |
*
* @param {Secrets_Field_CommentInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_field_comment = /** @type {((inputs?: Secrets_Field_CommentInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Field_CommentInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_field_comment(inputs)
	return en_secrets_field_comment(inputs)
});