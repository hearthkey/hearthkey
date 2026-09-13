/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Shell_Toggle_NavigationInputs */

const en_shell_toggle_navigation = /** @type {(inputs: Shell_Toggle_NavigationInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Toggle navigation`)
};

const en_xa2_shell_toggle_navigation = /** @type {(inputs: Shell_Toggle_NavigationInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťòĝĝłè ñàѵìĝàťìòñ ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Toggle navigation" |
*
* @param {Shell_Toggle_NavigationInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const shell_toggle_navigation = /** @type {((inputs?: Shell_Toggle_NavigationInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Shell_Toggle_NavigationInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_shell_toggle_navigation(inputs)
	return en_shell_toggle_navigation(inputs)
});