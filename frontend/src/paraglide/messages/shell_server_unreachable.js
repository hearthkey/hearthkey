/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Shell_Server_UnreachableInputs */

const en_shell_server_unreachable = /** @type {(inputs: Shell_Server_UnreachableInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`server unreachable`)
};

const en_xa2_shell_server_unreachable = /** @type {(inputs: Shell_Server_UnreachableInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[šèŕѵèŕ ùñŕèàçĥàƀłè ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "server unreachable" |
*
* @param {Shell_Server_UnreachableInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const shell_server_unreachable = /** @type {((inputs?: Shell_Server_UnreachableInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Shell_Server_UnreachableInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_shell_server_unreachable(inputs)
	return en_shell_server_unreachable(inputs)
});