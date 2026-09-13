/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Shell_DevelopmentInputs */

const en_shell_development = /** @type {(inputs: Shell_DevelopmentInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Development`)
};

const en_xa2_shell_development = /** @type {(inputs: Shell_DevelopmentInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ðèѵèłòþɱèñť ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Development" |
*
* @param {Shell_DevelopmentInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const shell_development = /** @type {((inputs?: Shell_DevelopmentInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Shell_DevelopmentInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_shell_development(inputs)
	return en_shell_development(inputs)
});