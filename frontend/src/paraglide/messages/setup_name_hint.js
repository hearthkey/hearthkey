/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Setup_Name_HintInputs */

const en_setup_name_hint = /** @type {(inputs: Setup_Name_HintInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`optional`)
};

const en_xa2_setup_name_hint = /** @type {(inputs: Setup_Name_HintInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[òþťìòñàł ъеz]`)
};

/**
* | output |
* | --- |
* | "optional" |
*
* @param {Setup_Name_HintInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const setup_name_hint = /** @type {((inputs?: Setup_Name_HintInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Setup_Name_HintInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_setup_name_hint(inputs)
	return en_setup_name_hint(inputs)
});