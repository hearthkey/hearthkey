/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Column_CommentInputs */

const en_secrets_column_comment = /** @type {(inputs: Secrets_Column_CommentInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Comment`)
};

const en_xa2_secrets_column_comment = /** @type {(inputs: Secrets_Column_CommentInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Çòɱɱèñť ъеz]`)
};

/**
* | output |
* | --- |
* | "Comment" |
*
* @param {Secrets_Column_CommentInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_column_comment = /** @type {((inputs?: Secrets_Column_CommentInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Column_CommentInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_column_comment(inputs)
	return en_secrets_column_comment(inputs)
});