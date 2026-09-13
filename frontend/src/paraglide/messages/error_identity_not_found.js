/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Identity_Not_FoundInputs */

const en_error_identity_not_found = /** @type {(inputs: Error_Identity_Not_FoundInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`That identity no longer exists.`)
};

const en_xa2_error_identity_not_found = /** @type {(inputs: Error_Identity_Not_FoundInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥàť ìðèñťìťý ñò łòñĝèŕ èҳìšťš. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "That identity no longer exists." |
*
* @param {Error_Identity_Not_FoundInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_identity_not_found = /** @type {((inputs?: Error_Identity_Not_FoundInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Identity_Not_FoundInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_identity_not_found(inputs)
	return en_error_identity_not_found(inputs)
});