/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Setup_PasswordInputs */

const en_setup_password = /** @type {(inputs: Setup_PasswordInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Password`)
};

const en_xa2_setup_password = /** @type {(inputs: Setup_PasswordInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Þàššŵòŕð ъеz]`)
};

/**
* | output |
* | --- |
* | "Password" |
*
* @param {Setup_PasswordInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const setup_password = /** @type {((inputs?: Setup_PasswordInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Setup_PasswordInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_setup_password(inputs)
	return en_setup_password(inputs)
});