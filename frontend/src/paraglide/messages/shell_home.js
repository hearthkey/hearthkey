/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Shell_HomeInputs */

const en_shell_home = /** @type {(inputs: Shell_HomeInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Hearthkey home`)
};

const en_xa2_shell_home = /** @type {(inputs: Shell_HomeInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ĥèàŕťĥķèý ĥòɱè ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Hearthkey home" |
*
* @param {Shell_HomeInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const shell_home = /** @type {((inputs?: Shell_HomeInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Shell_HomeInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_shell_home(inputs)
	return en_shell_home(inputs)
});