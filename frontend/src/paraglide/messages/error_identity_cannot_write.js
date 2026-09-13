/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Identity_Cannot_WriteInputs */

const en_error_identity_cannot_write = /** @type {(inputs: Error_Identity_Cannot_WriteInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Machine identities may not write secrets.`)
};

const en_xa2_error_identity_cannot_write = /** @type {(inputs: Error_Identity_Cannot_WriteInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ṁàçĥìñè ìðèñťìťìèš ɱàý ñòť ŵŕìťè šèçŕèťš. ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "Machine identities may not write secrets." |
*
* @param {Error_Identity_Cannot_WriteInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_identity_cannot_write = /** @type {((inputs?: Error_Identity_Cannot_WriteInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Identity_Cannot_WriteInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_identity_cannot_write(inputs)
	return en_error_identity_cannot_write(inputs)
});