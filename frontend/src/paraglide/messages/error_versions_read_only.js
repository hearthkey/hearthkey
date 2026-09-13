/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Versions_Read_OnlyInputs */

const en_error_versions_read_only = /** @type {(inputs: Error_Versions_Read_OnlyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Earlier versions cannot be changed.`)
};

const en_xa2_error_versions_read_only = /** @type {(inputs: Error_Versions_Read_OnlyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Èàŕłìèŕ ѵèŕšìòñš çàññòť ƀè çĥàñĝèð. ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "Earlier versions cannot be changed." |
*
* @param {Error_Versions_Read_OnlyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_versions_read_only = /** @type {((inputs?: Error_Versions_Read_OnlyInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Versions_Read_OnlyInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_versions_read_only(inputs)
	return en_error_versions_read_only(inputs)
});